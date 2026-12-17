<script setup lang="ts">
import { ArrowLeftRight, GitCompareArrows, Layers } from 'lucide-vue-next'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import {
  api,
  type BaselineRecord,
  type CompareBaselinesRequest,
  type DatabaseRecord,
  type DiffOptions,
  type DiffSideKind,
  type ServerView,
} from '../types/api'

export interface ComparePreset {
  leftKind: DiffSideKind
  leftServerId?: string
  leftId: string
  rightKind: DiffSideKind
  rightServerId?: string
  rightId: string
  autoRun?: boolean
  crossDbDefaults?: boolean
}

const props = defineProps<{
  servers: ServerView[]
  baselines: BaselineRecord[]
  loading?: boolean
  preset?: ComparePreset | null
}>()

const emit = defineEmits<{
  (e: 'run', req: CompareBaselinesRequest): void
  (e: 'preset-consumed'): void
}>()

const { t } = useI18n()

const leftKind = ref<DiffSideKind>('baseline')
const leftBaselineId = ref('')
const leftServerId = ref('')
const leftDbId = ref('')

const rightKind = ref<DiffSideKind>('current_db')
const rightBaselineId = ref('')
const rightServerId = ref('')
const rightDbId = ref('')

const dbsByServer = reactive<Record<string, DatabaseRecord[]>>({})

const options = reactive<DiffOptions>({
  ignore_schema: false,
  ignore_whitespace: true,
  ignore_comments: true,
  normalize_self_db_name: true,
  include_permissions: true,
})

const leftDbs = computed(() => dbsByServer[leftServerId.value] ?? [])
const rightDbs = computed(() => dbsByServer[rightServerId.value] ?? [])

const effectiveLeftId = computed(() =>
  leftKind.value === 'baseline' ? leftBaselineId.value : leftDbId.value
)
const effectiveRightId = computed(() =>
  rightKind.value === 'baseline' ? rightBaselineId.value : rightDbId.value
)

const canRun = computed(() => Boolean(effectiveLeftId.value && effectiveRightId.value && !props.loading))

const dbErrorsByServer = reactive<Record<string, string>>({})
let leftLoadSeq = 0
let rightLoadSeq = 0

async function ensureDbs(serverId: string, force = false): Promise<DatabaseRecord[]> {
  if (!serverId) return []
  if (!force && dbsByServer[serverId]) return dbsByServer[serverId]
  delete dbErrorsByServer[serverId]
  try {
    const list = (await api.listServerDatabases(serverId)) ?? []
    dbsByServer[serverId] = [...list].sort((a, b) => a.name.localeCompare(b.name))
    return dbsByServer[serverId]
  } catch (err) {
    // N5: never cache [] on error (would poison the server list permanently inside KeepAlive).
    delete dbsByServer[serverId]
    dbErrorsByServer[serverId] = err instanceof Error ? err.message : String(err)
    return []
  }
}

async function selectLeftServer(srvId: string, preferDbId?: string, force = false): Promise<void> {
  const seq = ++leftLoadSeq
  leftServerId.value = srvId
  const list = await ensureDbs(srvId, force)
  if (seq !== leftLoadSeq) return
  leftDbId.value = (preferDbId && list.some((d) => d.id === preferDbId) ? preferDbId : list[0]?.id) || ''
}

async function selectRightServer(srvId: string, preferDbId?: string, force = false): Promise<void> {
  const seq = ++rightLoadSeq
  rightServerId.value = srvId
  const list = await ensureDbs(srvId, force)
  if (seq !== rightLoadSeq) return
  rightDbId.value = (preferDbId && list.some((d) => d.id === preferDbId) ? preferDbId : list[0]?.id) || ''
}

function runCompare(): void {
  if (!effectiveLeftId.value || !effectiveRightId.value) return
  emit('run', {
    left_kind: leftKind.value,
    left_id: effectiveLeftId.value,
    right_kind: rightKind.value,
    right_id: effectiveRightId.value,
    options: { ...options },
  })
}

function swapSides(): void {
  const prevLKind = leftKind.value
  const prevLBl = leftBaselineId.value
  const prevLSrv = leftServerId.value
  const prevLDb = leftDbId.value

  leftKind.value = rightKind.value
  leftBaselineId.value = rightBaselineId.value
  leftServerId.value = rightServerId.value
  leftDbId.value = rightDbId.value

  rightKind.value = prevLKind
  rightBaselineId.value = prevLBl
  rightServerId.value = prevLSrv
  rightDbId.value = prevLDb
}

async function applyCrossDbPreset(): Promise<void> {
  leftKind.value = 'current_db'
  rightKind.value = 'current_db'
  options.ignore_whitespace = true
  options.ignore_comments = true
  options.normalize_self_db_name = true
  const firstSrv = props.servers[0]?.id || ''
  const secondSrv = props.servers[1]?.id || firstSrv
  if (firstSrv) {
    await selectLeftServer(firstSrv)
    const seq = ++rightLoadSeq
    rightServerId.value = secondSrv
    const listR = await ensureDbs(secondSrv)
    if (seq !== rightLoadSeq) return
    if (secondSrv === firstSrv && listR.length > 1) {
      rightDbId.value = listR[1]!.id
    } else {
      rightDbId.value = listR[0]?.id || ''
    }
  }
}

watch(
  () => props.preset,
  async (p) => {
    if (!p) return
    leftKind.value = p.leftKind
    rightKind.value = p.rightKind
    if (p.crossDbDefaults) {
      options.ignore_whitespace = true
      options.ignore_comments = true
      options.normalize_self_db_name = true
    }
    if (p.leftKind === 'baseline') {
      leftBaselineId.value = p.leftId
    } else {
      await selectLeftServer(p.leftServerId || props.servers[0]?.id || '', p.leftId)
    }
    if (p.rightKind === 'baseline') {
      rightBaselineId.value = p.rightId
    } else {
      await selectRightServer(p.rightServerId || props.servers[0]?.id || '', p.rightId)
    }
    const rightMatched = !p.rightId || p.rightKind === 'baseline' || rightDbId.value === p.rightId
    const leftMatched = !p.leftId || p.leftKind === 'baseline' || leftDbId.value === p.leftId
    emit('preset-consumed')
    if (p.autoRun && leftMatched && rightMatched && effectiveLeftId.value && effectiveRightId.value) {
      runCompare()
    }
  },
  { immediate: true }
)

watch(
  () => [props.servers, props.baselines],
  async () => {
    if (!leftBaselineId.value && props.baselines[0]) {
      leftBaselineId.value = props.baselines[0].id
    }
    if (!rightBaselineId.value && props.baselines[1]) {
      rightBaselineId.value = props.baselines[1].id
    }
    if (!leftServerId.value && props.servers[0]) {
      await selectLeftServer(props.servers[0].id)
    }
    if (!rightServerId.value && props.servers[0]) {
      await selectRightServer(props.servers[0].id)
    }
  },
  { immediate: true }
)
</script>

<template>
  <section data-testid="baseline-compare-panel" class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="compare-cross-db-preset"
          class="inline-flex items-center gap-1.5 rounded-lg border border-indigo-200 bg-indigo-50 px-2.5 py-1.5 text-xs font-semibold text-indigo-900 hover:bg-indigo-100"
          @click="applyCrossDbPreset"
        >
          <Layers class="h-3.5 w-3.5" />
          {{ t('history.compareCrossDbPresetBtn') }}
        </button>
        <button
          type="button"
          data-testid="compare-swap-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="swapSides"
        >
          <ArrowLeftRight class="h-3.5 w-3.5" />
          {{ t('history.compareSwapBtn') }}
        </button>
      </div>

      <button
        type="button"
        data-testid="compare-run-btn"
        :disabled="!canRun"
        class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-4 py-1.5 text-xs font-semibold text-white shadow-xs hover:bg-slate-800 disabled:opacity-50"
        @click="runCompare"
      >
        <GitCompareArrows class="h-3.5 w-3.5" />
        {{ loading ? t('history.comparingBtn') : t('history.compareRunBtn') }}
      </button>
    </div>

    <div class="grid grid-cols-1 gap-3 lg:grid-cols-2">
      <!-- Side A -->
      <div class="space-y-2 rounded-lg border border-slate-200 bg-slate-50/70 p-3 text-xs">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="font-bold text-tejon-navy">{{ t('history.compareLeftTitle') }}</span>
          <div class="flex rounded-lg border border-slate-300 bg-white p-0.5 text-[11px]">
            <button
              type="button"
              data-testid="compare-left-kind-baseline"
              class="rounded-md px-2 py-0.5 font-semibold"
              :class="leftKind === 'baseline' ? 'bg-tejon-navy text-white' : 'text-slate-600'"
              @click="leftKind = 'baseline'"
            >
              {{ t('history.compareSideBaseline') }}
            </button>
            <button
              type="button"
              data-testid="compare-left-kind-current"
              class="rounded-md px-2 py-0.5 font-semibold"
              :class="leftKind === 'current_db' ? 'bg-tejon-navy text-white' : 'text-slate-600'"
              @click="leftKind = 'current_db'"
            >
              {{ t('history.compareSideCurrent') }}
            </button>
          </div>
        </div>

        <select
          v-if="leftKind === 'baseline'"
          v-model="leftBaselineId"
          data-testid="compare-left-baseline"
          class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="" disabled>{{ t('history.compareBaselinePlaceholder') }}</option>
          <option v-for="b in baselines" :key="b.id" :value="b.id">
            {{ b.label }} ({{ b.server_name }} / {{ b.database_name }})
          </option>
        </select>

        <div v-else class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <select
            :value="leftServerId"
            data-testid="compare-left-server"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
            @change="selectLeftServer(($event.target as HTMLSelectElement).value)"
          >
            <option value="" disabled>{{ t('history.serverPlaceholder') }}</option>
            <option v-for="s in servers" :key="s.id" :value="s.id">{{ s.name }} ({{ s.engine }})</option>
          </select>
          <select
            v-model="leftDbId"
            data-testid="compare-left-db"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          >
            <option value="" disabled>{{ t('history.databasePlaceholder') }}</option>
            <option v-for="d in leftDbs" :key="d.id" :value="d.id">{{ d.name }}</option>
          </select>
          <div
            v-if="leftServerId && dbErrorsByServer[leftServerId]"
            role="alert"
            data-testid="compare-left-db-error"
            class="col-span-full flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-[11px] text-rose-800"
          >
            <span>{{ t('history.loadDatabasesError', { error: dbErrorsByServer[leftServerId] ?? '' }) }}</span>
            <button
              type="button"
              data-testid="compare-left-db-retry"
              class="rounded border border-rose-300 bg-white px-2 py-0.5 font-semibold text-rose-800 hover:bg-rose-100"
              @click="selectLeftServer(leftServerId, undefined, true)"
            >
              {{ t('common.retry') }}
            </button>
          </div>
        </div>
      </div>

      <!-- Side B -->
      <div class="space-y-2 rounded-lg border border-slate-200 bg-slate-50/70 p-3 text-xs">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="font-bold text-tejon-navy">{{ t('history.compareRightTitle') }}</span>
          <div class="flex rounded-lg border border-slate-300 bg-white p-0.5 text-[11px]">
            <button
              type="button"
              data-testid="compare-right-kind-baseline"
              class="rounded-md px-2 py-0.5 font-semibold"
              :class="rightKind === 'baseline' ? 'bg-tejon-navy text-white' : 'text-slate-600'"
              @click="rightKind = 'baseline'"
            >
              {{ t('history.compareSideBaseline') }}
            </button>
            <button
              type="button"
              data-testid="compare-right-kind-current"
              class="rounded-md px-2 py-0.5 font-semibold"
              :class="rightKind === 'current_db' ? 'bg-tejon-navy text-white' : 'text-slate-600'"
              @click="rightKind = 'current_db'"
            >
              {{ t('history.compareSideCurrent') }}
            </button>
          </div>
        </div>

        <select
          v-if="rightKind === 'baseline'"
          v-model="rightBaselineId"
          data-testid="compare-right-baseline"
          class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="" disabled>{{ t('history.compareBaselinePlaceholder') }}</option>
          <option v-for="b in baselines" :key="b.id" :value="b.id">
            {{ b.label }} ({{ b.server_name }} / {{ b.database_name }})
          </option>
        </select>

        <div v-else class="grid grid-cols-1 gap-2 sm:grid-cols-2">
          <select
            :value="rightServerId"
            data-testid="compare-right-server"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
            @change="selectRightServer(($event.target as HTMLSelectElement).value)"
          >
            <option value="" disabled>{{ t('history.serverPlaceholder') }}</option>
            <option v-for="s in servers" :key="s.id" :value="s.id">{{ s.name }} ({{ s.engine }})</option>
          </select>
          <select
            v-model="rightDbId"
            data-testid="compare-right-db"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          >
            <option value="" disabled>{{ t('history.databasePlaceholder') }}</option>
            <option v-for="d in rightDbs" :key="d.id" :value="d.id">{{ d.name }}</option>
          </select>
          <div
            v-if="rightServerId && dbErrorsByServer[rightServerId]"
            role="alert"
            data-testid="compare-right-db-error"
            class="col-span-full flex flex-wrap items-center justify-between gap-2 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-[11px] text-rose-800"
          >
            <span>{{ t('history.loadDatabasesError', { error: dbErrorsByServer[rightServerId] ?? '' }) }}</span>
            <button
              type="button"
              data-testid="compare-right-db-retry"
              class="rounded border border-rose-300 bg-white px-2 py-0.5 font-semibold text-rose-800 hover:bg-rose-100"
              @click="selectRightServer(rightServerId, undefined, true)"
            >
              {{ t('common.retry') }}
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- Comparison Options -->
    <div class="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-slate-100 pt-2.5 text-[11px] text-slate-700">
      <span class="font-bold text-slate-500 uppercase">{{ t('history.compareOptionsTitle') }}:</span>
      <label class="inline-flex items-center gap-1.5">
        <input v-model="options.ignore_whitespace" type="checkbox" data-testid="opt-ignore-whitespace" />
        {{ t('history.optIgnoreWhitespace') }}
      </label>
      <label class="inline-flex items-center gap-1.5">
        <input v-model="options.ignore_comments" type="checkbox" data-testid="opt-ignore-comments" />
        {{ t('history.optIgnoreComments') }}
      </label>
      <label class="inline-flex items-center gap-1.5">
        <input v-model="options.normalize_self_db_name" type="checkbox" data-testid="opt-normalize-self-db" />
        {{ t('history.optNormalizeSelfDb') }}
      </label>
      <label class="inline-flex items-center gap-1.5">
        <input v-model="options.ignore_schema" type="checkbox" data-testid="opt-ignore-schema" />
        {{ t('history.optIgnoreSchema') }}
      </label>
      <label class="inline-flex items-center gap-1.5">
        <input v-model="options.include_permissions" type="checkbox" data-testid="opt-include-permissions" />
        {{ t('history.optIncludePermissions') }}
      </label>
    </div>
  </section>
</template>
