<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import {
  Activity,
  Pencil,
  Play,
  Plus,
  ShieldCheck,
  Sparkles,
  Square,
  Trash2,
} from 'lucide-vue-next'
import AuditResultPanel from '../components/AuditResultPanel.vue'
import ServerFormModal from '../components/ServerFormModal.vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import type { SaveServerRequest, ServerView } from '../types/api'

const appStore = useAppStore()
const store = useServersStore()
const basket = useContextBasketStore()
const { locale, t } = useI18n()

const showFormModal = ref(false)
const editingServer = ref<ServerView | null>(null)
const formSaving = ref(false)
const formError = ref<string | null>(null)
const actionError = ref<string | null>(null)
const deleteTarget = ref<ServerView | null>(null)
const deletingServer = ref(false)
const deleteModalRef = ref<HTMLElement | null>(null)
const ephemeralPasswords = reactive<Record<string, string>>({})
const basketFeedbackId = ref<string | null>(null)
let basketFeedbackTimer: ReturnType<typeof setTimeout> | null = null

useModalA11y({
  open: () => Boolean(deleteTarget.value),
  containerRef: deleteModalRef,
  dismissible: () => !deletingServer.value,
  onClose: cancelDelete,
})

onMounted(() => {
  store.bindScanEvents()
  void store.fetchServers()
})

onUnmounted(() => {
  if (basketFeedbackTimer !== null) {
    clearTimeout(basketFeedbackTimer)
    basketFeedbackTimer = null
  }
})

function openCreateModal(): void {
  editingServer.value = null
  formError.value = null
  showFormModal.value = true
}

function openEditModal(srv: ServerView): void {
  editingServer.value = srv
  formError.value = null
  showFormModal.value = true
}

async function handleSaveServer(req: SaveServerRequest): Promise<void> {
  formSaving.value = true
  formError.value = null
  try {
    await store.saveServer(req)
    showFormModal.value = false
  } catch (err) {
    formError.value = err instanceof Error ? err.message : String(err)
  } finally {
    formSaving.value = false
  }
}

function requestDelete(srv: ServerView): void {
  actionError.value = null
  deleteTarget.value = srv
}

function cancelDelete(): void {
  if (deletingServer.value) return
  deleteTarget.value = null
}

async function confirmDelete(): Promise<void> {
  const srv = deleteTarget.value
  if (!srv) return
  deletingServer.value = true
  actionError.value = null
  try {
    await store.deleteServer(srv.id)
    delete ephemeralPasswords[srv.id]
    deleteTarget.value = null
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : String(err)
  } finally {
    deletingServer.value = false
  }
}

async function handleAudit(srv: ServerView): Promise<void> {
  actionError.value = null
  try {
    await store.testAndAuditServer(srv.id, ephemeralPasswords[srv.id] ?? '')
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleScan(srv: ServerView): Promise<void> {
  actionError.value = null
  try {
    await store.startScan(srv.id, ephemeralPasswords[srv.id] ?? '')
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleCancelScan(srv: ServerView): Promise<void> {
  actionError.value = null
  try {
    await store.cancelScan(srv.id)
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleToggleOverride(srv: ServerView, allowed: boolean): Promise<void> {
  actionError.value = null
  try {
    await store.toggleROOverride(srv, allowed)
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : String(err)
  }
}

async function handleRefreshScript(srv: ServerView): Promise<void> {
  actionError.value = null
  try {
    await store.fetchReadOnlyScript(srv.id)
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : String(err)
  }
}

function isScanDisabled(srv: ServerView): boolean {
  if (srv.scanning || store.busyServerIds[srv.id]) return true
  if (srv.last_audit_status === 'amber' && !srv.ro_override_allowed) return true
  return false
}

function formatVersionLabel(srv: ServerView): string {
  const parts = [srv.engine_version, srv.engine_edition].filter((v) => v && v.trim().length > 0)
  return parts.join(' · ')
}

function formatLastScanned(ts: string): string {
  const trimmed = ts?.trim() ?? ''
  if (!trimmed) return t('servers.noScans')
  const dt = new Date(trimmed)
  if (Number.isNaN(dt.getTime())) return t('servers.lastScanned', { date: trimmed })
  const dateLocale = locale.value.startsWith('en') ? 'en-US' : 'es-ES'
  return t('servers.lastScanned', {
    date: dt.toLocaleString(dateLocale, {
      dateStyle: 'short',
      timeStyle: 'short',
    }),
  })
}

function addServerToBasket(srv: ServerView): void {
  basket.addServers([srv.id], { [srv.id]: srv.name })
  basketFeedbackId.value = srv.id
  if (basketFeedbackTimer !== null) {
    clearTimeout(basketFeedbackTimer)
  }
  basketFeedbackTimer = setTimeout(() => {
    basketFeedbackId.value = null
    basketFeedbackTimer = null
  }, 2000)
}
</script>

<template>
  <section class="space-y-6">
    <header class="flex flex-wrap items-center justify-between gap-4">
      <div>
        <h2 class="text-xl font-bold text-tejon-navy">{{ t('servers.title') }}</h2>
        <p class="text-sm text-slate-600">
          {{ t('servers.subtitle') }}
        </p>
      </div>
      <button
        type="button"
        data-testid="add-server-btn"
        class="inline-flex items-center gap-2 rounded-lg bg-tejon-emerald-dark px-4 py-2 text-sm font-semibold text-white shadow-sm transition hover:bg-[#07663E]"
        @click="openCreateModal"
      >
        <Plus class="h-4 w-4" />
        {{ t('servers.addBtn') }}
      </button>
    </header>

    <div
      v-if="actionError || store.error"
      role="alert"
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-xs text-red-800"
    >
      <span>{{ actionError || store.error }}</span>
      <button
        type="button"
        class="shrink-0 rounded border border-red-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-red-800 hover:bg-red-100"
        @click="appStore.showHelpModal = true"
      >
        {{ t('nav.help') }}
      </button>
    </div>

    <div
      v-if="!store.loading && store.servers.length === 0"
      class="rounded-xl border border-dashed border-slate-300 bg-white p-10 text-center"
    >
      <ShieldCheck class="mx-auto h-10 w-10 text-tejon-emerald" />
      <h3 class="mt-3 text-base font-semibold text-tejon-navy">{{ t('servers.emptyTitle') }}</h3>
      <p class="mt-1 text-sm text-slate-500">
        {{ t('servers.emptyDesc') }}
      </p>
      <button
        type="button"
        class="mt-4 inline-flex items-center gap-2 rounded-lg bg-tejon-navy px-4 py-2 text-xs font-semibold text-white hover:bg-slate-800"
        @click="openCreateModal"
      >
        <Plus class="h-4 w-4" />
        {{ t('servers.emptyBtn') }}
      </button>
    </div>

    <div class="space-y-4">
      <article
        v-for="srv in store.servers"
        :key="srv.id"
        :data-testid="`server-card-${srv.id}`"
        class="rounded-xl border border-slate-200 bg-white p-5 shadow-sm"
      >
        <div class="flex flex-wrap items-start justify-between gap-4">
          <div class="space-y-1.5">
            <div class="flex flex-wrap items-center gap-2">
              <h3 class="text-base font-bold text-tejon-navy">{{ srv.name }}</h3>
              <span class="rounded bg-slate-100 px-2 py-0.5 text-[11px] font-semibold uppercase text-slate-700">
                {{ srv.engine }}
              </span>

              <span
                v-if="srv.engine_version || srv.engine_edition"
                :data-testid="`version-badge-${srv.id}`"
                class="rounded-full bg-indigo-50 px-2.5 py-0.5 text-[11px] font-medium text-indigo-800 border border-indigo-200"
              >
                {{ formatVersionLabel(srv) }}
              </span>

              <span
                v-if="srv.tls_mode === 'legacy_tls10'"
                :data-testid="`legacy-tls-badge-${srv.id}`"
                class="rounded-full bg-amber-100 px-2.5 py-0.5 text-[11px] font-semibold text-amber-900 border border-amber-300"
              >
                TLS: legacy_tls10
              </span>

              <span
                class="rounded-full px-2.5 py-0.5 text-[11px] font-semibold"
                :class="{
                  'bg-emerald-100 text-emerald-800': srv.last_audit_status === 'green',
                  'bg-amber-100 text-amber-900': srv.last_audit_status === 'amber',
                  'bg-red-100 text-red-800': srv.last_audit_status === 'red',
                  'bg-slate-100 text-slate-600': !srv.last_audit_status,
                }"
              >
                {{
                  srv.last_audit_status === 'green'
                    ? t('servers.auditGreen')
                    : srv.last_audit_status === 'amber'
                      ? t('servers.auditAmber')
                      : srv.last_audit_status === 'red'
                        ? t('servers.auditRed')
                        : t('servers.auditNone')
                }}
              </span>
            </div>

            <p class="text-xs text-slate-600">
              <span class="font-mono">{{ srv.host }}{{ srv.port > 0 ? ':' + srv.port : '' }}</span>
              <span v-if="srv.instance_name"> · {{ t('servers.instance') }}: {{ srv.instance_name }}</span>
              <span> · {{ t('servers.defaultDb') }}: {{ srv.default_db || t('servers.defaultDbFallback') }}</span>
              <span> · {{ t('servers.user') }}: {{ srv.username || srv.auth_mode }}</span>
              <span v-if="srv.database_count > 0"> · {{ t('servers.catalogedDbs', { count: srv.database_count }) }}</span>
            </p>
            <p :data-testid="`last-scanned-${srv.id}`" class="text-[11px] text-slate-500">
              {{ formatLastScanned(srv.last_scanned_at) }}
            </p>
          </div>

          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              :data-testid="`add-server-basket-${srv.id}`"
              class="inline-flex items-center gap-1 rounded-lg border border-tejon-emerald-dark bg-white px-2.5 py-1.5 text-xs font-semibold text-tejon-emerald-dark transition hover:bg-emerald-50"
              @click="addServerToBasket(srv)"
            >
              <Sparkles class="h-3.5 w-3.5" />
              {{ basketFeedbackId === srv.id ? `${t('common.addToContext')} (✓ ${basket.totalCount})` : t('common.addToContext') }}
            </button>

            <button
              type="button"
              :data-testid="`audit-btn-${srv.id}`"
              :disabled="store.busyServerIds[srv.id] || srv.scanning"
              class="inline-flex items-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 text-xs font-semibold text-tejon-navy transition hover:bg-slate-50 disabled:opacity-50"
              @click="handleAudit(srv)"
            >
              <Activity class="h-3.5 w-3.5" />
              {{ t('servers.auditBtn') }}
            </button>

            <button
              v-if="!srv.scanning"
              type="button"
              :data-testid="`scan-btn-${srv.id}`"
              :disabled="isScanDisabled(srv)"
              :title="srv.last_audit_status === 'red' ? t('servers.scanPartialTitle') : undefined"
              class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-[#07663E] disabled:cursor-not-allowed disabled:opacity-45"
              @click="handleScan(srv)"
            >
              <Play class="h-3.5 w-3.5" />
              {{ t('servers.scanBtn') }}
            </button>

            <button
              v-else
              type="button"
              :data-testid="`cancel-btn-${srv.id}`"
              class="inline-flex items-center gap-1.5 rounded-lg bg-red-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-red-700"
              @click="handleCancelScan(srv)"
            >
              <Square class="h-3.5 w-3.5" />
              {{ t('common.cancel') }}
            </button>

            <button
              type="button"
              class="rounded-lg border border-slate-200 p-1.5 text-slate-600 hover:bg-slate-100"
              :title="t('servers.editTitle')"
              @click="openEditModal(srv)"
            >
              <Pencil class="h-3.5 w-3.5" />
            </button>
            <button
              type="button"
              :data-testid="`delete-btn-${srv.id}`"
              class="rounded-lg border border-slate-200 p-1.5 text-red-600 hover:bg-red-50"
              :title="t('servers.deleteTitle')"
              @click="requestDelete(srv)"
            >
              <Trash2 class="h-3.5 w-3.5" />
            </button>
          </div>
        </div>

        <div
          v-if="!srv.save_password && srv.auth_mode !== 'windows_sspi'"
          class="mt-3 flex flex-wrap items-center gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs"
        >
          <label :for="`ephemeral-${srv.id}`" class="font-medium text-slate-700">
            {{ t('servers.ephemeralLabel') }}
          </label>
          <input
            :id="`ephemeral-${srv.id}`"
            v-model="ephemeralPasswords[srv.id]"
            type="password"
            class="w-56 rounded border border-slate-300 bg-white px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
            :placeholder="t('servers.ephemeralPlaceholder')"
          />
        </div>

        <div
          v-if="srv.scanning || store.scanProgress[srv.id] || store.lastScanDone[srv.id]"
          class="mt-3 space-y-1.5 rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs"
        >
          <template v-if="srv.scanning || store.scanProgress[srv.id]">
            <div class="flex items-center justify-between font-medium text-slate-700">
              <span>{{ store.scanProgress[srv.id]?.message || t('servers.scanningFallback') }}</span>
              <span>{{ store.scanProgress[srv.id]?.percent ?? 0 }}%</span>
            </div>
            <div class="h-2 w-full overflow-hidden rounded-full bg-slate-200">
              <div
                class="h-full bg-tejon-emerald transition-all"
                :style="{ width: `${store.scanProgress[srv.id]?.percent ?? 0}%` }"
              />
            </div>
          </template>
          <ul v-if="store.scanWarnings[srv.id]?.length" class="space-y-1 pt-1 text-[11px] text-amber-800">
            <li v-for="(w, idx) in store.scanWarnings[srv.id]" :key="idx">
              ⚠ {{ w.database ? `[${w.database}] ` : '' }}{{ w.warning }}
            </li>
          </ul>
          <p v-if="store.lastScanDone[srv.id] && !srv.scanning" class="text-[11px] text-slate-600">
            {{
              t('servers.scanDoneSummary', {
                status: store.lastScanDone[srv.id].status,
                dbs: store.lastScanDone[srv.id].db_count,
                objs: store.lastScanDone[srv.id].object_count,
                routines: store.lastScanDone[srv.id].routine_count,
              })
            }}
            <span
              v-if="store.lastScanDone[srv.id].status === 'failed' && store.lastScanDone[srv.id].error_message"
              class="ml-1 font-medium text-red-700"
            >
              — {{ store.lastScanDone[srv.id].error_message }}
            </span>
          </p>
        </div>

        <AuditResultPanel
          :server-id="srv.id"
          :status="srv.last_audit_status"
          :report="store.auditReports[srv.id] ?? null"
          :script-text="store.roScripts[srv.id] ?? ''"
          :ro-override-allowed="srv.ro_override_allowed"
          @toggle-override="(allowed) => handleToggleOverride(srv, allowed)"
          @refresh-script="handleRefreshScript(srv)"
          @open-help="appStore.showHelpModal = true"
        />
      </article>
    </div>

    <ServerFormModal
      :open="showFormModal"
      :server="editingServer"
      :saving="formSaving"
      :error="formError"
      @close="showFormModal = false"
      @save="handleSaveServer"
    />

    <div
      v-if="deleteTarget"
      ref="deleteModalRef"
      role="dialog"
      aria-modal="true"
      aria-labelledby="delete-server-modal-title"
      data-testid="delete-server-modal"
      class="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/70 p-4 backdrop-blur-sm"
    >
      <div class="w-full max-w-md rounded-xl border border-slate-200 bg-white shadow-2xl">
        <div class="border-b border-slate-200 px-6 py-4">
          <h3 id="delete-server-modal-title" class="text-base font-bold text-tejon-navy">{{ t('servers.deleteModalTitle') }}</h3>
        </div>
        <div class="space-y-2 px-6 py-4 text-xs text-slate-700">
          <p>
            {{ t('servers.deleteConfirmQuestion') }}
            <strong class="text-tejon-navy">{{ deleteTarget.name }}</strong>?
          </p>
          <p class="rounded-lg border border-red-200 bg-red-50 p-3 text-red-800">
            {{ t('servers.deleteCascadeWarn') }}
          </p>
        </div>
        <div class="flex justify-end gap-2 border-t border-slate-200 px-6 py-3">
          <button
            type="button"
            data-testid="cancel-delete-server-btn"
            :disabled="deletingServer"
            class="rounded-lg border border-slate-300 px-4 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
            @click="cancelDelete"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="button"
            data-testid="confirm-delete-server-btn"
            :disabled="deletingServer"
            class="rounded-lg bg-red-600 px-4 py-1.5 text-xs font-semibold text-white hover:bg-red-700 disabled:opacity-50"
            @click="confirmDelete"
          >
            {{ deletingServer ? t('servers.deleting') : t('servers.deleteModalTitle') }}
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
