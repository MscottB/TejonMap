<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Database, Search, SlidersHorizontal, X } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { useModalA11y } from '../composables/useModalA11y'
import {
  getApi,
  type DatabaseRecord,
  type ScanLoadProfile,
  type ServerView,
  type StartScanRequest,
} from '../types/api'

const props = defineProps<{
  open: boolean
  server: ServerView | null
  ephemeralPassword: string
  failedDatabases?: string[]
  initialSelectedDatabases?: string[]
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'start', req: StartScanRequest): void
}>()

const { t } = useI18n()

const loadProfile = ref<ScanLoadProfile>('ultra_low')
const scopeMode = ref<'all' | 'selected'>('all')
const incremental = ref(true)
const includeSystemDBs = ref(false)
const dbSearch = ref('')
const loadingDBs = ref(false)
const dbLoadError = ref<string | null>(null)
const catalogDBs = ref<DatabaseRecord[]>([])
let dbLoadSeq = 0
const selectedDBNames = ref<string[]>([])

const isMSSQL = computed(() => props.server?.engine === 'mssql')
const isMySQLFamily = computed(
  () => props.server?.engine === 'mysql' || props.server?.engine === 'mariadb'
)
const supportsSystemDBToggle = computed(() => isMSSQL.value || isMySQLFamily.value)

function dbNameKey(name: string): string {
  const trimmed = name.trim()
  return props.server?.engine === 'postgres' ? trimmed : trimmed.toLowerCase()
}

const failedDBNames = computed(() => {
  const out: string[] = []
  const seen = new Set<string>()
  for (const raw of props.failedDatabases ?? []) {
    const clean = raw.trim()
    const key = dbNameKey(clean)
    if (!clean || seen.has(key)) continue
    seen.add(key)
    out.push(clean)
  }
  return out
})

const failedRank = computed(() => {
  const map = new Map<string, number>()
  failedDBNames.value.forEach((name, idx) => map.set(dbNameKey(name), idx))
  return map
})

function isFailedDB(name: string): boolean {
  return failedRank.value.has(dbNameKey(name))
}

const selectableDBs = computed<DatabaseRecord[]>(() => {
  const byKey = new Map<string, DatabaseRecord>()
  const merged: DatabaseRecord[] = []
  for (const db of catalogDBs.value) {
    const key = dbNameKey(db.name)
    if (!byKey.has(key)) {
      byKey.set(key, db)
      merged.push(db)
    }
  }
  const extraNames = [...failedDBNames.value, ...(props.initialSelectedDatabases ?? [])]
  for (const raw of extraNames) {
    const clean = raw.trim()
    const key = dbNameKey(clean)
    if (!clean || byKey.has(key)) continue
    const synthetic: DatabaseRecord = {
      id: `extra:${key}`,
      server_id: props.server?.id ?? '',
      name: clean,
      state: 'ONLINE',
      accessible: true,
      owner: '',
      collation: '',
      size_mb: 0,
      metadata_json: '',
      last_seen_at: '',
    }
    byKey.set(key, synthetic)
    merged.push(synthetic)
  }
  return merged.sort((a, b) => {
    const ra = failedRank.value.get(dbNameKey(a.name))
    const rb = failedRank.value.get(dbNameKey(b.name))
    if (ra !== undefined && rb !== undefined) return ra - rb
    if (ra !== undefined) return -1
    if (rb !== undefined) return 1
    return 0
  })
})

const filteredDBs = computed(() => {
  const q = dbSearch.value
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .trim()
    .toLowerCase()
  if (!q) return selectableDBs.value
  return selectableDBs.value.filter((db) =>
    db.name
      .normalize('NFD')
      .replace(/[\u0300-\u036f]/g, '')
      .toLowerCase()
      .includes(q)
  )
})

const canStart = computed(() => {
  if (!props.server) return false
  if (scopeMode.value === 'selected' && selectedDBNames.value.length === 0) return false
  return true
})

async function loadCatalogDatabases(srvId: string): Promise<void> {
  const seq = ++dbLoadSeq
  dbLoadError.value = null
  const client = getApi()
  if (!srvId || typeof client.listServerDatabases !== 'function') {
    loadingDBs.value = false
    return
  }
  loadingDBs.value = true
  try {
    const list = (await client.listServerDatabases(srvId)) ?? []
    if (seq !== dbLoadSeq || !props.open || props.server?.id !== srvId) return
    catalogDBs.value = list.filter((d) => d.accessible)
  } catch (err) {
    if (seq === dbLoadSeq) {
      catalogDBs.value = []
      dbLoadError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === dbLoadSeq) loadingDBs.value = false
  }
}

watch(
  () => [props.open, props.server?.id] as const,
  ([isOpen, srvId]) => {
    if (!isOpen || !srvId) {
      dbLoadSeq++
      loadingDBs.value = false
      dbLoadError.value = null
      return
    }
    const preselected = (props.initialSelectedDatabases ?? []).map((n) => n.trim()).filter(Boolean)
    loadProfile.value = 'ultra_low'
    scopeMode.value = preselected.length > 0 ? 'selected' : 'all'
    incremental.value = preselected.length === 0
    includeSystemDBs.value = false
    dbSearch.value = ''
    selectedDBNames.value = Array.from(new Set(preselected))
    catalogDBs.value = []
    void loadCatalogDatabases(srvId)
  },
  { immediate: true }
)

function toggleDB(name: string): void {
  if (selectedDBNames.value.includes(name)) {
    selectedDBNames.value = selectedDBNames.value.filter((n) => n !== name)
  } else {
    selectedDBNames.value = [...selectedDBNames.value, name]
  }
}

function selectAllFiltered(): void {
  const set = new Set(selectedDBNames.value)
  for (const db of filteredDBs.value) {
    set.add(db.name)
  }
  selectedDBNames.value = Array.from(set)
}

function selectFailedOnly(): void {
  selectedDBNames.value = [...failedDBNames.value]
  incremental.value = false
}

function clearSelection(): void {
  selectedDBNames.value = []
}

function handleSubmit(): void {
  if (!props.server || !canStart.value) return
  emit('start', {
    server_id: props.server.id,
    ephemeral_password: props.ephemeralPassword,
    load_profile: loadProfile.value,
    include_system_dbs: supportsSystemDBToggle.value ? includeSystemDBs.value : false,
    target_databases: scopeMode.value === 'selected' ? [...selectedDBNames.value] : [],
    force_full_scan: !incremental.value,
  })
}

const dialogRef = ref<HTMLElement | null>(null)
useModalA11y({
  open: () => Boolean(props.open && props.server),
  containerRef: dialogRef,
  onClose: () => emit('close'),
})
</script>

<template>
  <div
    v-if="open && server"
    role="dialog"
    aria-modal="true"
    aria-labelledby="scan-options-modal-title"
    data-testid="scan-options-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4"
    @click.self="emit('close')"
  >
    <div ref="dialogRef" tabindex="-1" class="w-full max-w-lg rounded-2xl border border-slate-200 bg-white shadow-2xl">
      <header class="flex items-center justify-between border-b border-slate-200 px-5 py-3.5">
        <div class="flex items-center gap-2">
          <SlidersHorizontal class="h-4 w-4 text-tejon-emerald-dark" />
          <div>
            <h3 id="scan-options-modal-title" class="text-sm font-bold text-tejon-navy">{{ t('servers.scanOptsTitle') }}</h3>
            <p class="text-[11px] text-slate-500">{{ server.name }} ({{ server.engine.toUpperCase() }})</p>
          </div>
        </div>
        <button
          type="button"
          class="rounded-lg p-1 text-slate-500 hover:bg-slate-100"
          :aria-label="t('common.close')"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </header>

      <div class="max-h-[72vh] space-y-4 overflow-y-auto px-5 py-4 text-xs">
        <!-- Load profile -->
        <fieldset class="space-y-2">
          <legend class="font-bold text-slate-800">{{ t('servers.scanOptsProfileTitle') }}</legend>
          <label
            class="flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 transition"
            :class="loadProfile === 'ultra_low' ? 'border-tejon-emerald bg-emerald-50/50' : 'border-slate-200 hover:bg-slate-50'"
          >
            <input
              v-model="loadProfile"
              type="radio"
              value="ultra_low"
              data-testid="scan-profile-ultra-low"
              class="mt-0.5 text-tejon-emerald"
            />
            <div>
              <p class="font-semibold text-tejon-navy">{{ t('servers.scanOptsUltraLowTitle') }}</p>
              <p class="mt-0.5 text-[11px] text-slate-600">{{ t('servers.scanOptsUltraLowDesc') }}</p>
            </div>
          </label>
          <label
            class="flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 transition"
            :class="loadProfile === 'standard' ? 'border-tejon-emerald bg-emerald-50/50' : 'border-slate-200 hover:bg-slate-50'"
          >
            <input
              v-model="loadProfile"
              type="radio"
              value="standard"
              data-testid="scan-profile-standard"
              class="mt-0.5 text-tejon-emerald"
            />
            <div>
              <p class="font-semibold text-tejon-navy">{{ t('servers.scanOptsStandardTitle') }}</p>
              <p class="mt-0.5 text-[11px] text-slate-600">{{ t('servers.scanOptsStandardDesc') }}</p>
            </div>
          </label>
        </fieldset>

        <!-- Database scope -->
        <fieldset class="space-y-2">
          <legend class="font-bold text-slate-800">{{ t('servers.scanOptsScopeTitle') }}</legend>
          <div class="flex flex-wrap gap-3">
            <label class="inline-flex cursor-pointer items-center gap-1.5 font-medium text-slate-700">
              <input v-model="scopeMode" type="radio" value="all" data-testid="scan-scope-all" />
              <span>{{ t('servers.scanOptsScopeAll') }}</span>
            </label>
            <label
              class="inline-flex items-center gap-1.5 font-medium"
              :class="selectableDBs.length === 0 ? 'cursor-not-allowed text-slate-400' : 'cursor-pointer text-slate-700'"
            >
              <input
                v-model="scopeMode"
                type="radio"
                value="selected"
                data-testid="scan-scope-selected"
                :disabled="selectableDBs.length === 0"
              />
              <span>{{ t('servers.scanOptsScopeSelected', { count: selectableDBs.length }) }}</span>
            </label>
          </div>

          <div
            v-if="dbLoadError"
            role="alert"
            data-testid="scan-opts-db-error"
            class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-[11px] text-rose-800"
          >
            <span>{{ t('servers.scanOptsDbLoadError', { error: dbLoadError }) }}</span>
            <button
              type="button"
              data-testid="scan-opts-db-retry"
              :disabled="loadingDBs"
              class="rounded border border-rose-300 bg-white px-2 py-0.5 font-semibold text-rose-800 hover:bg-rose-100 disabled:opacity-50"
              @click="server && loadCatalogDatabases(server.id)"
            >
              {{ t('common.retry') }}
            </button>
          </div>

          <div
            v-if="scopeMode === 'selected'"
            class="space-y-2 rounded-xl border border-slate-200 bg-slate-50 p-3"
          >
            <div class="flex flex-wrap items-center gap-2">
              <div class="relative flex-1">
                <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
                <input
                  v-model="dbSearch"
                  type="text"
                  data-testid="scan-opts-db-search"
                  :placeholder="t('servers.scanOptsDbSearchPlaceholder')"
                  :aria-label="t('servers.scanOptsDbSearchPlaceholder')"
                  class="w-full rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
                />
              </div>
              <button
                v-if="failedDBNames.length > 0"
                type="button"
                data-testid="scan-opts-select-failed"
                class="rounded border border-amber-400 bg-amber-50 px-2 py-1 text-[11px] font-semibold text-amber-950 hover:bg-amber-100"
                @click="selectFailedOnly"
              >
                {{ t('servers.scanOptsSelectFailed', { count: failedDBNames.length }) }}
              </button>
              <button
                type="button"
                class="rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
                @click="selectAllFiltered"
              >
                {{ t('servers.scanOptsSelectAll') }}
              </button>
              <button
                type="button"
                class="rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
                @click="clearSelection"
              >
                {{ t('servers.scanOptsClearAll') }}
              </button>
            </div>

            <p v-if="loadingDBs" class="py-3 text-center text-[11px] text-slate-500">
              {{ t('servers.scanOptsLoadingDbs') }}
            </p>
            <p
              v-else-if="filteredDBs.length === 0"
              data-testid="scan-opts-db-no-matches"
              class="py-3 text-center text-[11px] text-slate-500"
            >
              {{ t('servers.scanOptsDbNoMatches') }}
            </p>
            <div v-else class="max-h-44 space-y-1 overflow-y-auto pr-1">
              <label
                v-for="db in filteredDBs"
                :key="db.id"
                class="flex cursor-pointer items-center gap-2 rounded-md bg-white px-2.5 py-1.5 hover:bg-emerald-50/50"
              >
                <input
                  type="checkbox"
                  :checked="selectedDBNames.includes(db.name)"
                  @change="toggleDB(db.name)"
                />
                <Database class="h-3 w-3 shrink-0 text-tejon-emerald-dark" />
                <span class="truncate font-mono text-[11px] text-slate-800">{{ db.name }}</span>
                <span
                  v-if="isFailedDB(db.name)"
                  class="ml-auto shrink-0 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
                >
                  {{ t('servers.scanOptsFailedBadge') }}
                </span>
              </label>
            </div>
            <p role="status" class="text-[11px] text-slate-500">
              <template v-if="dbSearch.trim()">
                {{ t('servers.scanOptsDbMatchCount', { shown: filteredDBs.length, total: selectableDBs.length }) }} ·
              </template>
              {{ t('servers.scanOptsSelectedCount', { count: selectedDBNames.length }) }}
            </p>
          </div>
        </fieldset>

        <!-- Incremental & System DBs -->
        <div class="space-y-2 rounded-xl border border-slate-200 bg-slate-50/70 p-3">
          <label class="flex cursor-pointer items-start gap-2">
            <input
              v-model="incremental"
              type="checkbox"
              data-testid="scan-opts-incremental"
              class="mt-0.5"
            />
            <div>
              <span class="font-semibold text-slate-800">{{ t('servers.scanOptsIncrementalTitle') }}</span>
              <p class="text-[11px] text-slate-500">{{ t('servers.scanOptsIncrementalDesc') }}</p>
            </div>
          </label>

          <label v-if="supportsSystemDBToggle" class="flex cursor-pointer items-start gap-2 pt-1">
            <input
              v-model="includeSystemDBs"
              type="checkbox"
              data-testid="scan-opts-include-system"
              class="mt-0.5"
            />
            <div>
              <span class="font-semibold text-slate-800">
                {{
                  isMySQLFamily
                    ? t('servers.scanOptsIncludeSystemMysqlTitle')
                    : t('servers.scanOptsIncludeSystemTitle')
                }}
              </span>
              <p class="text-[11px] text-slate-500">
                {{
                  isMySQLFamily
                    ? t('servers.scanOptsIncludeSystemMysqlDesc')
                    : t('servers.scanOptsIncludeSystemDesc')
                }}
              </p>
            </div>
          </label>
        </div>
      </div>

      <footer class="flex items-center justify-end gap-2 border-t border-slate-200 px-5 py-3">
        <button
          type="button"
          class="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="emit('close')"
        >
          {{ t('common.cancel') }}
        </button>
        <button
          type="button"
          data-testid="scan-opts-start-btn"
          :disabled="!canStart"
          class="rounded-lg bg-tejon-emerald-dark px-3.5 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E] disabled:opacity-45"
          @click="handleSubmit"
        >
          {{ t('servers.scanOptsStartBtn') }}
        </button>
      </footer>
    </div>
  </div>
</template>
