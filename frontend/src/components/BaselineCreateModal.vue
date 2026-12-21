<script setup lang="ts">
import { Database, History, RefreshCw, X } from 'lucide-vue-next'
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { useModalA11y } from '../composables/useModalA11y'
import {
  api,
  getApi,
  type BaselineCategory,
  type BaselineRecord,
  type DatabaseRecord,
  type ScanDoneEvent,
  type ScanProgressEvent,
  type ServerView,
  type UnsubscribeFn,
} from '../types/api'
import { BASELINE_CATEGORIES, baselineCategoryKey, formatLocalDateTimeLabel } from '../utils/baselines'

const props = defineProps<{
  open: boolean
  servers: ServerView[]
  initialServerId?: string
  initialDatabaseId?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'created', baseline: BaselineRecord, warning?: string): void
}>()

const { t } = useI18n()

const selectedServerId = ref('')
const databases = ref<DatabaseRecord[]>([])
const loadingDatabases = ref(false)
const selectedDatabaseId = ref('')
const label = ref('')
const category = ref<BaselineCategory>('pre_deploy')
const notes = ref('')
const includeAnnotations = ref(true)
const captureSource = ref<'local' | 'rescan'>('local')
const ephemeralPassword = ref('')

const saving = ref(false)
const rescanning = ref(false)
const rescanStatus = ref('')
const rescanWarning = ref<string | null>(null)
const error = ref<string | null>(null)

let dbSeq = 0
let unsubProgress: UnsubscribeFn | null = null
let unsubDone: UnsubscribeFn | null = null

const selectedServer = computed(
  () => props.servers.find((s) => s.id === selectedServerId.value) ?? null
)
const selectedDatabase = computed(
  () => databases.value.find((d) => d.id === selectedDatabaseId.value) ?? null
)
const needsEphemeralPassword = computed(() => {
  const srv = selectedServer.value
  if (!srv || captureSource.value !== 'rescan') return false
  if (srv.save_password) return false
  return srv.auth_mode === 'sql' || srv.auth_mode === 'pg_password'
})

let abortPendingScan: (() => void) | null = null

function cleanupScanListeners(): void {
  if (unsubProgress) {
    unsubProgress()
    unsubProgress = null
  }
  if (unsubDone) {
    unsubDone()
    unsubDone = null
  }
  if (abortPendingScan) {
    const abort = abortPendingScan
    abortPendingScan = null
    abort()
  }
}

onUnmounted(() => {
  cleanupScanListeners()
})

function suggestLabel(dbName: string): string {
  return `${dbName} — ${formatLocalDateTimeLabel(new Date())}`
}

async function loadDatabasesForServer(serverId: string, preferDbId?: string): Promise<void> {
  const seq = ++dbSeq
  databases.value = []
  selectedDatabaseId.value = ''
  if (!serverId) return
  loadingDatabases.value = true
  try {
    const list = (await api.listServerDatabases(serverId)) ?? []
    if (seq !== dbSeq) return
    databases.value = [...list].sort((a, b) => a.name.localeCompare(b.name))
    const chosen =
      (preferDbId && databases.value.find((d) => d.id === preferDbId)) ||
      databases.value[0] ||
      null
    if (chosen) {
      selectedDatabaseId.value = chosen.id
      if (!label.value.trim()) {
        label.value = suggestLabel(chosen.name)
      }
    }
  } catch (err) {
    if (seq === dbSeq) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === dbSeq) {
      loadingDatabases.value = false
    }
  }
}

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) {
      cleanupScanListeners()
      return
    }
    error.value = null
    rescanStatus.value = ''
    rescanWarning.value = null
    rescanning.value = false
    saving.value = false
    captureSource.value = 'local'
    ephemeralPassword.value = ''
    label.value = ''
    notes.value = ''
    category.value = 'pre_deploy'
    includeAnnotations.value = true

    const srvId =
      (props.initialServerId && props.servers.some((s) => s.id === props.initialServerId)
        ? props.initialServerId
        : props.servers[0]?.id) || ''
    selectedServerId.value = srvId
    void loadDatabasesForServer(srvId, props.initialDatabaseId)
  },
  { immediate: true }
)

watch(
  () => props.servers,
  (srvs) => {
    if (!props.open || selectedServerId.value || srvs.length === 0) return
    const srvId =
      (props.initialServerId && srvs.some((s) => s.id === props.initialServerId)
        ? props.initialServerId
        : srvs[0]?.id) || ''
    if (srvId) {
      selectedServerId.value = srvId
      void loadDatabasesForServer(srvId, props.initialDatabaseId)
    }
  }
)

function handleServerChange(): void {
  label.value = ''
  void loadDatabasesForServer(selectedServerId.value)
}

function handleDatabaseChange(): void {
  if (selectedDatabase.value) {
    label.value = suggestLabel(selectedDatabase.value.name)
  }
}

function matchesScanEvent(
  ev: { scan_run_id?: string; server_id?: string },
  expectedRunId: string,
  expectedServerId: string
): boolean {
  if (expectedRunId && ev.scan_run_id) {
    return ev.scan_run_id === expectedRunId
  }
  if (expectedRunId && !ev.scan_run_id) {
    return ev.server_id === expectedServerId
  }
  return ev.server_id === expectedServerId
}

async function runSingleDBScanAndWait(serverId: string, dbName: string): Promise<string | null> {
  cleanupScanListeners()
  const client = getApi()
  let expectedRunId = ''
  let settled = false
  const bufferedDone: ScanDoneEvent[] = []
  let settleResolve: ((warn: string | null) => void) | null = null
  let settleReject: ((err: Error) => void) | null = null

  const evaluateDone = (ev: ScanDoneEvent): void => {
    if (settled) return
    settled = true
    abortPendingScan = null
    cleanupScanListeners()
    const scannedAny = (ev.db_count ?? 0) > 0 || (ev.unchanged_count ?? 0) > 0
    if (ev.status === 'completed' || (ev.status === 'partial' && scannedAny)) {
      if (ev.status === 'partial') {
        const detail = ev.warnings?.slice(0, 2).join('; ') || ev.error_message || 'partial'
        settleResolve?.(t('history.rescanPartialWarn', { detail }))
      } else {
        settleResolve?.(null)
      }
      return
    }
    const detail = ev.error_message || ev.warnings?.slice(0, 2).join('; ') || ''
    settleReject?.(
      new Error(
        t('history.rescanFailed', {
          status: ev.status || 'failed',
          detail,
        })
      )
    )
  }

  const waitPromise = new Promise<string | null>((resolve, reject) => {
    settleResolve = resolve
    settleReject = reject
    abortPendingScan = () => {
      if (!settled) {
        settled = true
        reject(new Error('scan cancelled'))
      }
    }
    // B13: subscribe BEFORE calling startScanWithOptions so fast scans cannot race past listener registration.
    unsubProgress = client.eventsOn<ScanProgressEvent>('scan:progress', (ev) => {
      if (!matchesScanEvent(ev, expectedRunId, serverId)) return
      rescanStatus.value = t('history.rescanProgress', {
        db: ev.database || dbName,
        percent: ev.percent ?? 0,
        message: ev.message || '',
      })
    })
    unsubDone = client.eventsOn<ScanDoneEvent>('scan:done', (ev) => {
      if (!expectedRunId) {
        if (ev.server_id === serverId) bufferedDone.push(ev)
        return
      }
      if (!matchesScanEvent(ev, expectedRunId, serverId)) return
      evaluateDone(ev)
    })
  })

  try {
    expectedRunId = await api.startScanWithOptions({
      server_id: serverId,
      ephemeral_password: ephemeralPassword.value,
      target_databases: [dbName],
      force_full_scan: true,
    })
  } catch (err) {
    settled = true
    abortPendingScan = null
    cleanupScanListeners()
    throw err
  }

  for (const ev of bufferedDone) {
    if (matchesScanEvent(ev, expectedRunId, serverId)) {
      evaluateDone(ev)
      break
    }
  }

  return waitPromise
}

async function handleSubmit(): Promise<void> {
  if (!selectedServerId.value || !selectedDatabaseId.value || !selectedDatabase.value) return
  error.value = null
  rescanWarning.value = null
  saving.value = true

  try {
    let partialWarning: string | null = null
    if (captureSource.value === 'rescan') {
      rescanning.value = true
      rescanStatus.value = t('history.rescanProgress', {
        db: selectedDatabase.value.name,
        percent: 0,
        message: '',
      })
      partialWarning = await runSingleDBScanAndWait(
        selectedServerId.value,
        selectedDatabase.value.name
      )
      rescanning.value = false
      if (partialWarning) {
        rescanStatus.value = partialWarning
        rescanWarning.value = partialWarning
      }
    }

    const created = await api.createDatabaseBaseline({
      server_id: selectedServerId.value,
      database_id: selectedDatabaseId.value,
      label: label.value.trim() || suggestLabel(selectedDatabase.value.name),
      category: category.value,
      notes: notes.value.trim(),
      include_annotations: includeAnnotations.value,
    })
    emit('created', created, partialWarning || undefined)
  } catch (err) {
    if (props.open) {
      error.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    abortPendingScan = null
    cleanupScanListeners()
    rescanning.value = false
    saving.value = false
  }
}

const dialogRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => props.open,
  containerRef: dialogRef,
  dismissible: () => !saving.value,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="open"
    data-testid="baseline-create-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs"
    role="dialog"
    aria-modal="true"
    aria-labelledby="baseline-create-modal-title"
    @click.self="!saving && emit('close')"
  >
    <div ref="dialogRef" tabindex="-1" class="w-full max-w-lg rounded-2xl border border-slate-200 bg-white shadow-2xl">
      <header class="flex items-start justify-between gap-3 border-b border-slate-200 px-5 py-4">
        <div class="flex items-start gap-2.5">
          <div class="mt-0.5 rounded-lg bg-tejon-navy/10 p-2 text-tejon-navy">
            <History class="h-4 w-4" />
          </div>
          <div>
            <h3 id="baseline-create-modal-title" class="text-base font-bold text-tejon-navy">{{ t('history.createTitle') }}</h3>
            <p class="mt-0.5 text-xs text-slate-600">{{ t('history.createSubtitle') }}</p>
          </div>
        </div>
        <button
          type="button"
          class="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
          :disabled="saving"
          :aria-label="t('common.close')"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </header>

      <form class="space-y-4 px-5 py-4 text-xs" @submit.prevent="handleSubmit">
        <p v-if="error" role="alert" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-red-700">
          {{ error }}
        </p>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <label class="space-y-1">
            <span class="font-semibold text-slate-700">{{ t('history.serverLabel') }}</span>
            <select
              v-model="selectedServerId"
              data-testid="baseline-create-server"
              required
              :disabled="saving"
              class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
              @change="handleServerChange"
            >
              <option value="" disabled>{{ t('history.serverPlaceholder') }}</option>
              <option v-for="srv in servers" :key="srv.id" :value="srv.id">
                {{ srv.name }} ({{ srv.engine }})
              </option>
            </select>
          </label>

          <label class="space-y-1">
            <span class="font-semibold text-slate-700">{{ t('history.databaseLabel') }}</span>
            <select
              v-model="selectedDatabaseId"
              data-testid="baseline-create-database"
              required
              :disabled="saving || loadingDatabases || databases.length === 0"
              class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none disabled:bg-slate-50"
              @change="handleDatabaseChange"
            >
              <option value="" disabled>
                {{ databases.length === 0 ? t('history.noDatabases') : t('history.databasePlaceholder') }}
              </option>
              <option v-for="db in databases" :key="db.id" :value="db.id">
                {{ db.name }}
              </option>
            </select>
          </label>
        </div>

        <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
          <label class="space-y-1 sm:col-span-2">
            <span class="font-semibold text-slate-700">{{ t('history.labelField') }}</span>
            <input
              v-model="label"
              type="text"
              data-testid="baseline-create-label"
              required
              :disabled="saving"
              :placeholder="t('history.labelPlaceholder')"
              class="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
            />
          </label>

          <label class="space-y-1">
            <span class="font-semibold text-slate-700">{{ t('history.categoryField') }}</span>
            <select
              v-model="category"
              data-testid="baseline-create-category"
              :disabled="saving"
              class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
            >
              <option v-for="cat in BASELINE_CATEGORIES" :key="cat" :value="cat">
                {{ t(baselineCategoryKey(cat) as never) }}
              </option>
            </select>
          </label>
        </div>

        <label class="block space-y-1">
          <span class="font-semibold text-slate-700">{{ t('history.notesField') }}</span>
          <textarea
            v-model="notes"
            data-testid="baseline-create-notes"
            rows="2"
            :disabled="saving"
            :placeholder="t('history.notesPlaceholder')"
            class="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          />
        </label>

        <label class="flex items-center gap-2 rounded-lg border border-slate-200 bg-slate-50 px-3 py-2">
          <input
            v-model="includeAnnotations"
            type="checkbox"
            data-testid="baseline-create-include-annotations"
            :disabled="saving"
            class="h-3.5 w-3.5 rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span class="font-medium text-slate-700">{{ t('history.includeAnnotationsLabel') }}</span>
        </label>

        <fieldset class="space-y-2">
          <legend class="font-semibold text-slate-700">{{ t('history.sourceSectionTitle') }}</legend>
          <div class="grid grid-cols-1 gap-2 sm:grid-cols-2">
            <label
              class="flex cursor-pointer items-start gap-2 rounded-lg border p-2.5 transition"
              :class="captureSource === 'local' ? 'border-tejon-navy bg-slate-50' : 'border-slate-200 hover:bg-slate-50/70'"
            >
              <input
                v-model="captureSource"
                type="radio"
                value="local"
                data-testid="baseline-source-local"
                :disabled="saving"
                class="mt-0.5"
              />
              <span>
                <span class="flex items-center gap-1 font-semibold text-tejon-navy">
                  <Database class="h-3.5 w-3.5" />
                  {{ t('history.sourceLocalTitle') }}
                </span>
                <span class="mt-0.5 block text-[11px] text-slate-600">{{ t('history.sourceLocalDesc') }}</span>
              </span>
            </label>

            <label
              class="flex cursor-pointer items-start gap-2 rounded-lg border p-2.5 transition"
              :class="captureSource === 'rescan' ? 'border-tejon-navy bg-slate-50' : 'border-slate-200 hover:bg-slate-50/70'"
            >
              <input
                v-model="captureSource"
                type="radio"
                value="rescan"
                data-testid="baseline-source-rescan"
                :disabled="saving"
                class="mt-0.5"
              />
              <span>
                <span class="flex items-center gap-1 font-semibold text-tejon-navy">
                  <RefreshCw class="h-3.5 w-3.5" />
                  {{ t('history.sourceRescanTitle') }}
                </span>
                <span class="mt-0.5 block text-[11px] text-slate-600">{{ t('history.sourceRescanDesc') }}</span>
              </span>
            </label>
          </div>
        </fieldset>

        <label v-if="needsEphemeralPassword" class="block space-y-1">
          <span class="font-semibold text-slate-700">{{ t('history.ephemeralPasswordLabel') }}</span>
          <input
            v-model="ephemeralPassword"
            type="password"
            autocomplete="off"
            :disabled="saving"
            :placeholder="t('history.ephemeralPasswordPlaceholder')"
            class="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          />
        </label>

        <p
          v-if="rescanning && rescanStatus"
          class="rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-[11px] font-medium text-sky-900"
        >
          {{ rescanStatus }}
        </p>

        <p
          v-if="rescanWarning"
          data-testid="baseline-rescan-partial-warning"
          role="status"
          class="rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-[11px] font-medium text-amber-950"
        >
          {{ rescanWarning }}
        </p>

        <footer class="flex items-center justify-end gap-2 border-t border-slate-200 pt-3">
          <button
            type="button"
            class="rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-semibold text-slate-700 hover:bg-slate-50"
            :disabled="saving"
            @click="emit('close')"
          >
            {{ t('common.cancel') }}
          </button>
          <button
            type="submit"
            data-testid="baseline-create-submit"
            :disabled="saving || !selectedDatabaseId"
            class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-4 py-1.5 font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          >
            <History class="h-3.5 w-3.5" />
            {{
              rescanning
                ? t('history.rescanningBtn')
                : saving
                  ? t('history.savingBtn')
                  : t('history.saveBaselineBtn')
            }}
          </button>
        </footer>
      </form>
    </div>
  </div>
</template>
