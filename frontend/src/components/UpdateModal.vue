<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  ArrowRight,
  CheckCircle2,
  Download,
  ExternalLink,
  Info,
  RefreshCw,
  ShieldAlert,
  Sparkles,
  X,
} from 'lucide-vue-next'
import iconUrl from '../assets/tejonmap-icon.png'
import PolicyBanner from './PolicyBanner.vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import type { UpdateCheckResult, UpdateProgressEvent, UpdateSettings } from '../types/api'

const props = defineProps<{
  open: boolean
  appVersion?: string
  settings: UpdateSettings
  checkResult: UpdateCheckResult | null
  checking: boolean
  downloading: boolean
  progress: UpdateProgressEvent | null
  error: string | null
  suppressed?: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'check'): void
  (e: 'toggle-auto-check', enabled: boolean): void
  (e: 'download-install'): void
  (e: 'cancel-download'): void
  (e: 'open-release-page', url: string): void
}>()

const { locale, t } = useI18n()

const modalRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open && !props.suppressed,
  containerRef: modalRef,
  dismissible: () => !props.downloading,
  onClose: () => emit('close'),
})

const currentVersionDisplay = computed(() => {
  const fromCheck = props.checkResult?.current_version?.trim()
  if (fromCheck) return fromCheck
  const fromSettings = props.settings?.current_version?.trim()
  if (fromSettings) return fromSettings
  return props.appVersion?.trim() || '1.0.0-dev'
})

const blockedByPolicy = computed(() => Boolean(props.settings?.blocked_by_policy))
const installMode = computed(() => props.checkResult?.install_mode || props.settings?.install_mode || 'installed')
const isPortable = computed(() => installMode.value === 'portable')
const isUnsupported = computed(() => installMode.value === 'unsupported')
const hasUpdate = computed(() => Boolean(props.checkResult?.update_available))

const statusBadge = computed(() => {
  if (blockedByPolicy.value) {
    return { label: t('updates.statusBlocked'), cls: 'bg-amber-100 text-amber-900 border-amber-300' }
  }
  if (props.checking) {
    return { label: t('updates.statusChecking'), cls: 'bg-slate-100 text-slate-700 border-slate-300' }
  }
  if (hasUpdate.value) {
    return { label: t('updates.statusAvailable'), cls: 'bg-emerald-100 text-emerald-900 border-emerald-300' }
  }
  return { label: t('updates.statusUpToDate'), cls: 'bg-slate-100 text-slate-700 border-slate-200' }
})

const parsedNotesLines = computed<Array<{ text: string; isBullet: boolean }>>(() => {
  const raw = props.checkResult?.release_notes?.trim() ?? ''
  if (!raw) return []
  return raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0 && !line.startsWith('#'))
    .map((line) => {
      const isBullet = line.startsWith('- ') || line.startsWith('* ') || line.startsWith('• ')
      const clean = (isBullet ? line.slice(2).trim() : line)
        .replace(/\*\*([^*]+)\*\*/g, '$1')
        .replace(/__([^_]+)__/g, '$1')
        .replace(/\*([^*]+)\*/g, '$1')
        .replace(/`([^`]+)`/g, '$1')
      return { text: clean, isBullet }
    })
})

const publishedDateLabel = computed(() => {
  const raw = props.checkResult?.published_at?.trim() ?? ''
  if (!raw) return ''
  const dt = new Date(raw)
  if (Number.isNaN(dt.getTime())) return raw
  const dateLocale = locale.value.startsWith('en') ? 'en-US' : 'es-ES'
  return dt.toLocaleDateString(dateLocale, { dateStyle: 'medium' })
})

const progressLabel = computed(() => {
  const phase = props.progress?.phase || 'downloading'
  if (phase === 'verifying') return t('updates.progressVerifying')
  if (phase === 'launching') return t('updates.progressLaunching')
  return t('updates.progressDownloading', { percent: props.progress?.percent ?? 0 })
})

function formatMegabytes(bytes?: number): string {
  if (!bytes || bytes <= 0) return ''
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

const progressBytesLabel = computed(() => {
  const dl = props.progress?.downloaded_bytes ?? 0
  const total = props.progress?.total_bytes ?? 0
  if (dl <= 0 && total <= 0) return ''
  if (total > 0) return `${formatMegabytes(dl)} / ${formatMegabytes(total)}`
  return formatMegabytes(dl)
})

const primaryUpdateBtnLabel = computed(() => {
  const ver = props.checkResult?.latest_version || ''
  return isPortable.value
    ? t('updates.installUpdateBtn', { version: ver })
    : t('updates.updateNowBtn', { version: ver })
})

function onAutoCheckChange(event: Event): void {
  const input = event.target as HTMLInputElement | null
  if (input) {
    emit('toggle-auto-check', input.checked)
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen && !props.checkResult && !props.checking && !blockedByPolicy.value) {
      emit('check')
    }
  }
)
</script>

<template>
  <div
    v-if="open"
    v-show="!suppressed"
    ref="modalRef"
    role="dialog"
    aria-modal="true"
    aria-labelledby="update-modal-title"
    data-testid="update-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4"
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
            <h2 id="update-modal-title" class="text-base font-semibold">{{ t('updates.title') }}</h2>
            <p class="text-xs text-slate-300">{{ t('updates.subtitle') }}</p>
          </div>
        </div>
        <button
          type="button"
          data-testid="update-close-x-btn"
          :disabled="downloading"
          class="rounded p-1 text-slate-300 hover:bg-white/10 hover:text-white disabled:opacity-40"
          :aria-label="t('common.close')"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <div class="space-y-4 p-6 text-xs text-slate-700">
        <!-- Always-visible Current Version summary card -->
        <div
          data-testid="update-current-version-card"
          class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-200 bg-slate-50 px-4 py-3"
        >
          <div class="space-y-0.5">
            <p class="text-[11px] font-medium uppercase tracking-wide text-slate-500">
              {{ t('updates.currentVersionLabel') }}
            </p>
            <p data-testid="update-current-version" class="font-mono text-sm font-bold text-tejon-navy">
              v{{ currentVersionDisplay }}
            </p>
          </div>
          <span
            data-testid="update-status-pill"
            class="inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-semibold"
            :class="statusBadge.cls"
          >
            <ShieldAlert v-if="blockedByPolicy" class="h-3.5 w-3.5" aria-hidden="true" />
            <Sparkles v-else-if="hasUpdate" class="h-3.5 w-3.5" aria-hidden="true" />
            <CheckCircle2 v-else-if="!checking" class="h-3.5 w-3.5" aria-hidden="true" />
            <RefreshCw v-else class="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
            <span>{{ statusBadge.label }}</span>
          </span>
        </div>

        <PolicyBanner
          v-if="blockedByPolicy"
          data-testid="update-policy-banner"
          :message="t('updates.policyBlockedBanner')"
        />

        <!-- Update available comparison & curated release notes -->
        <div
          v-if="hasUpdate && checkResult"
          data-testid="update-available-panel"
          class="space-y-3 rounded-lg border border-emerald-200 bg-emerald-50/60 p-4"
        >
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2 font-mono text-xs font-bold text-tejon-navy">
              <span class="rounded bg-white px-2 py-0.5 border border-slate-200">v{{ currentVersionDisplay }}</span>
              <ArrowRight class="h-3.5 w-3.5 text-tejon-emerald-dark" aria-hidden="true" />
              <span
                data-testid="update-latest-version"
                class="rounded bg-tejon-emerald-dark px-2 py-0.5 text-white"
              >
                v{{ checkResult.latest_version }}
              </span>
            </div>
            <span v-if="publishedDateLabel" class="text-[11px] text-emerald-900">
              {{ t('updates.publishedLabel') }} {{ publishedDateLabel }}
            </span>
          </div>

          <div class="rounded-lg border border-emerald-200/80 bg-white p-3">
            <p class="font-semibold text-tejon-navy">
              {{ t('updates.releaseNotesTitle', { version: checkResult.latest_version }) }}
            </p>
            <ul
              v-if="parsedNotesLines.length > 0"
              data-testid="update-release-notes"
              class="mt-2 space-y-1 text-slate-700"
            >
              <li v-for="(item, idx) in parsedNotesLines" :key="idx" class="flex items-start gap-2">
                <span v-if="item.isBullet" class="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-tejon-emerald" />
                <span class="leading-relaxed">{{ item.text }}</span>
              </li>
            </ul>
            <p v-else class="mt-1.5 text-slate-500">{{ t('updates.noReleaseNotes') }}</p>
          </div>
        </div>

        <!-- Up-to-date or not checked state -->
        <div
          v-else-if="!blockedByPolicy && !checking"
          data-testid="update-uptodate-panel"
          class="space-y-2.5 rounded-lg border border-slate-200 bg-white px-4 py-3 text-slate-600"
        >
          <p v-if="checkResult">
            {{ t('updates.upToDateMessage', { version: `v${currentVersionDisplay}` }) }}
          </p>
          <p v-else>
            {{ t('updates.notCheckedYet') }}
          </p>
          <div
            v-if="checkResult && parsedNotesLines.length > 0"
            class="rounded-lg border border-slate-200/80 bg-slate-50/70 p-3"
          >
            <p class="font-semibold text-tejon-navy">
              {{ t('updates.releaseNotesTitle', { version: checkResult.latest_version }) }}
            </p>
            <ul
              data-testid="update-release-notes"
              class="mt-2 space-y-1 text-slate-700"
            >
              <li v-for="(item, idx) in parsedNotesLines" :key="idx" class="flex items-start gap-2">
                <span v-if="item.isBullet" class="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-tejon-emerald" />
                <span class="leading-relaxed">{{ item.text }}</span>
              </li>
            </ul>
          </div>
        </div>

        <!-- Portable mode informational note -->
        <div
          v-if="isPortable && !blockedByPolicy"
          data-testid="update-portable-notice"
          class="flex items-start gap-2.5 rounded-lg border border-sky-200 bg-sky-50/80 px-3.5 py-2.5 text-[11px] text-sky-950"
        >
          <Info class="mt-0.5 h-4 w-4 shrink-0 text-sky-700" aria-hidden="true" />
          <div>
            <p class="font-semibold">{{ t('updates.portableNoticeTitle') }}</p>
            <p class="mt-0.5 leading-relaxed text-sky-900">{{ t('updates.portableNoticeBody') }}</p>
          </div>
        </div>

        <!-- Non-Windows notice -->
        <p
          v-if="isUnsupported && hasUpdate"
          data-testid="update-unsupported-notice"
          class="rounded-lg border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-[11px] text-amber-950"
        >
          {{ t('updates.unsupportedNotice') }}
        </p>

        <!-- Download / SHA-256 verification progress -->
        <div
          v-if="downloading && progress"
          data-testid="update-progress-panel"
          class="space-y-2 rounded-lg border border-slate-200 bg-slate-50 p-3.5"
        >
          <div class="flex items-center justify-between gap-2 text-[11px] font-semibold text-tejon-navy">
            <span>{{ progressLabel }}</span>
            <span v-if="progressBytesLabel" class="font-mono text-slate-600">{{ progressBytesLabel }}</span>
          </div>
          <div
            role="progressbar"
            :aria-valuenow="progress.percent"
            aria-valuemin="0"
            aria-valuemax="100"
            class="h-2 w-full overflow-hidden rounded-full bg-slate-200"
          >
            <div
              class="h-full bg-tejon-emerald transition-all"
              :style="{ width: `${Math.min(100, Math.max(0, progress.percent))}%` }"
            />
          </div>
        </div>

        <!-- Error alert -->
        <p
          v-if="error"
          role="alert"
          data-testid="update-error-alert"
          class="rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-[11px] font-medium text-red-900"
        >
          {{ error }}
        </p>

        <!-- Automatic check preference toggle -->
        <label
          class="flex items-start gap-2.5 rounded-lg border border-slate-200 bg-slate-50/70 px-3.5 py-2.5"
          :class="blockedByPolicy ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'"
        >
          <input
            type="checkbox"
            data-testid="update-autocheck-toggle"
            :checked="settings.auto_check_updates && !blockedByPolicy"
            :disabled="blockedByPolicy || downloading"
            class="mt-0.5 h-4 w-4 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
            @change="onAutoCheckChange"
          />
          <span class="space-y-0.5">
            <span class="block font-medium text-slate-800">{{ t('updates.autoCheckLabel') }}</span>
            <span v-if="blockedByPolicy" class="block text-[11px] text-amber-800">
              {{ t('updates.autoCheckPolicyHint') }}
            </span>
          </span>
        </label>
      </div>

      <div class="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 px-6 py-3">
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            data-testid="update-check-now-btn"
            :disabled="checking || downloading || blockedByPolicy"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            @click="emit('check')"
          >
            <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': checking }" aria-hidden="true" />
            <span>{{ checking ? t('updates.checkingBtn') : t('updates.checkNowBtn') }}</span>
          </button>

          <button
            type="button"
            data-testid="update-open-github-btn"
            :disabled="downloading"
            class="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-600 hover:bg-slate-50 disabled:opacity-50"
            @click="emit('open-release-page', checkResult?.release_url || settings.repo_url)"
          >
            <ExternalLink class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ t('updates.viewOnGithubBtn') }}</span>
          </button>
        </div>

        <div class="flex items-center gap-2">
          <button
            v-if="downloading"
            type="button"
            data-testid="update-cancel-download-btn"
            class="rounded-lg border border-red-300 bg-red-50 px-3 py-2 text-xs font-semibold text-red-800 hover:bg-red-100"
            @click="emit('cancel-download')"
          >
            {{ t('updates.cancelDownloadBtn') }}
          </button>

          <button
            v-if="hasUpdate && !blockedByPolicy && !isUnsupported"
            type="button"
            data-testid="update-install-btn"
            :disabled="downloading || checking"
            class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-4 py-2 text-xs font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
            @click="emit('download-install')"
          >
            <Download class="h-3.5 w-3.5" aria-hidden="true" />
            <span>{{ primaryUpdateBtnLabel }}</span>
          </button>

          <button
            v-else
            type="button"
            data-testid="update-close-btn"
            :disabled="downloading"
            class="rounded-lg bg-tejon-navy px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
            @click="emit('close')"
          >
            {{ t('common.close') }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
