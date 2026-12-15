<script setup lang="ts">
import { GitBranch, GitFork, Network } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import CascadeChainPanel from './CascadeChainPanel.vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import LineageRoutineItem from './LineageRoutineItem.vue'
import { useI18n } from '../i18n'
import type { MapCascadeIntent } from '../stores/app'
import { getApi } from '../types/api'
import type { LineageRoutine, ObjectLineage } from '../types/api'

const PAGE_SIZE = 20

// Give objectId for a table/view ("what builds it, what it feeds") or routineId for a procedure.
const props = defineProps<{
  objectId?: string
  routineId?: string
  rootLabel?: string
  databaseId?: string
  databaseName?: string
}>()

const emit = defineEmits<{
  (e: 'open-object', id: string): void
  (e: 'open-routine', id: string, ctx: { databaseId: string; databaseName: string }): void
  (e: 'open-cascade-map', intent: MapCascadeIntent): void
}>()

const { t } = useI18n()

const activeTab = ref<'direct' | 'cascade'>('direct')
const loading = ref(false)
const error = ref('')
const objectLineage = ref<ObjectLineage | null>(null)
const routineLineage = ref<LineageRoutine | null>(null)
const triggerLimit = ref(PAGE_SIZE)
const writerLimit = ref(PAGE_SIZE)
const readerLimit = ref(PAGE_SIZE)
let seq = 0

const supported = computed(() => {
  const a = getApi()
  return props.objectId ? typeof a.getObjectLineage === 'function' : typeof a.getRoutineLineage === 'function'
})

const cascadeSupported = computed(() => typeof getApi().getExecutionCascade === 'function')

const rootKind = computed<'object' | 'routine'>(() => (props.objectId ? 'object' : 'routine'))
const rootId = computed(() => props.objectId || props.routineId || '')

watch(
  () => [props.objectId, props.routineId],
  async () => {
    const current = ++seq
    objectLineage.value = null
    routineLineage.value = null
    error.value = ''
    triggerLimit.value = PAGE_SIZE
    writerLimit.value = PAGE_SIZE
    readerLimit.value = PAGE_SIZE
    if (!supported.value || (!props.objectId && !props.routineId)) return
    loading.value = true
    try {
      const a = getApi()
      if (props.objectId) {
        const res = await a.getObjectLineage!(props.objectId)
        if (current === seq) objectLineage.value = res
      } else {
        const res = await a.getRoutineLineage!(props.routineId!)
        if (current === seq) routineLineage.value = res
      }
    } catch (e) {
      if (current === seq) error.value = e instanceof Error ? e.message : String(e)
    } finally {
      if (current === seq) loading.value = false
    }
  },
  { immediate: true }
)

function open(rt: LineageRoutine): void {
  emit('open-routine', rt.routine_id, { databaseId: rt.database_id, databaseName: rt.database_name })
}

function openMapFromHeader(): void {
  if (!rootId.value) return
  emit('open-cascade-map', {
    rootKind: rootKind.value,
    rootId: rootId.value,
    rootLabel: props.rootLabel,
    databaseId: props.databaseId,
    databaseName: props.databaseName,
    direction: 'downstream',
    writesOnly: true,
  })
}
</script>

<template>
  <section
    v-if="supported"
    class="rounded-xl border border-slate-200 bg-white p-4 shadow-xs"
    data-testid="lineage-card"
    :aria-busy="loading"
  >
    <div class="flex flex-wrap items-start justify-between gap-2">
      <div>
        <h3 class="flex items-center gap-2 text-sm font-semibold text-slate-900">
          <GitBranch class="h-4 w-4 text-tejon-emerald" aria-hidden="true" />
          {{ objectId ? t('lineage.objectTitle') : t('lineage.routineTitle') }}
        </h3>
        <p class="mt-1 text-[11px] text-slate-500">{{ t('lineage.staticNote') }}</p>
      </div>

      <div v-if="cascadeSupported" class="flex flex-wrap items-center gap-1.5">
        <div class="inline-flex overflow-hidden rounded-lg border border-slate-300 bg-white text-[11px]">
          <button
            type="button"
            data-testid="lineage-tab-direct"
            class="px-2.5 py-1 font-semibold transition"
            :class="activeTab === 'direct' ? 'bg-tejon-navy text-white' : 'text-slate-700 hover:bg-slate-100'"
            :aria-pressed="activeTab === 'direct'"
            @click="activeTab = 'direct'"
          >
            {{ t('lineage.tabDirect') }}
          </button>
          <button
            type="button"
            data-testid="lineage-tab-cascade"
            class="inline-flex items-center gap-1 px-2.5 py-1 font-semibold transition"
            :class="activeTab === 'cascade' ? 'bg-tejon-navy text-white' : 'text-slate-700 hover:bg-slate-100'"
            :aria-pressed="activeTab === 'cascade'"
            @click="activeTab = 'cascade'"
          >
            <GitFork class="h-3 w-3" />
            {{ t('lineage.tabCascade') }}
          </button>
        </div>
        <button
          v-if="activeTab === 'direct'"
          type="button"
          data-testid="lineage-open-map-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-50"
          @click="openMapFromHeader"
        >
          <Network class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          {{ t('lineage.openInMap') }}
        </button>
      </div>
    </div>

    <CascadeChainPanel
      v-if="activeTab === 'cascade' && cascadeSupported && rootId"
      :root-kind="rootKind"
      :root-id="rootId"
      :root-label="rootLabel"
      :database-id="databaseId"
      :database-name="databaseName"
      @open-object="(id) => emit('open-object', id)"
      @open-routine="(id, ctx) => emit('open-routine', id, ctx)"
      @open-map="(intent) => emit('open-cascade-map', intent)"
    />

    <template v-else>
      <p v-if="loading" class="mt-3 text-xs text-slate-500">{{ t('lineage.loading') }}</p>
      <p v-else-if="error" role="alert" class="mt-3 break-words text-xs text-red-700">{{ error }}</p>

      <template v-else-if="objectLineage">
        <p v-if="!objectLineage.job_stats_captured" class="mt-2 rounded border border-amber-200 bg-amber-50 px-2 py-1 text-[11px] text-amber-900">
          {{ t('lineage.jobsUnavailable') }}
        </p>

        <template v-if="(objectLineage.triggers?.length ?? 0) > 0">
          <h4 class="mt-3 text-xs font-semibold text-amber-900" data-testid="lineage-triggers-title">
            {{ t('lineage.triggersTitle', { count: objectLineage.triggers!.length }) }}
          </h4>
          <ul class="mt-2 space-y-2">
            <LineageRoutineItem
              v-for="rt in objectLineage.triggers!.slice(0, triggerLimit)"
              :key="rt.routine_id"
              :routine="rt"
              role="trigger"
              :routine-stats-captured="objectLineage.routine_stats_captured"
              :current-database="objectLineage.database_name"
              @open="open"
            />
          </ul>
          <ExplorerShowMoreButton
            v-if="objectLineage.triggers!.length > triggerLimit"
            :shown="triggerLimit"
            :total="objectLineage.triggers!.length"
            @more="triggerLimit += PAGE_SIZE"
          />
        </template>

        <h4 class="mt-3 text-xs font-semibold text-slate-800" data-testid="lineage-writers-title">
          {{ t('lineage.writersTitle', { count: objectLineage.writers.length }) }}
        </h4>
        <p v-if="objectLineage.writers.length === 0" class="mt-1 text-xs text-slate-500">{{ t('lineage.noWriters') }}</p>
        <ul v-else class="mt-2 space-y-2">
          <LineageRoutineItem
            v-for="rt in objectLineage.writers.slice(0, writerLimit)"
            :key="rt.routine_id"
            :routine="rt"
            role="writer"
            :routine-stats-captured="objectLineage.routine_stats_captured"
            :current-database="objectLineage.database_name"
            @open="open"
          />
        </ul>
        <ExplorerShowMoreButton
          v-if="objectLineage.writers.length > writerLimit"
          :shown="writerLimit"
          :total="objectLineage.writers.length"
          @more="writerLimit += PAGE_SIZE"
        />

        <h4 class="mt-4 text-xs font-semibold text-slate-800" data-testid="lineage-readers-title">
          {{ t('lineage.readersTitle', { count: objectLineage.readers.length }) }}
        </h4>
        <p v-if="objectLineage.readers.length === 0" class="mt-1 text-xs text-slate-500">{{ t('lineage.noReaders') }}</p>
        <ul v-else class="mt-2 space-y-2">
          <LineageRoutineItem
            v-for="rt in objectLineage.readers.slice(0, readerLimit)"
            :key="rt.routine_id"
            :routine="rt"
            role="reader"
            :routine-stats-captured="objectLineage.routine_stats_captured"
            :current-database="objectLineage.database_name"
            @open="open"
          />
        </ul>
        <ExplorerShowMoreButton
          v-if="objectLineage.readers.length > readerLimit"
          :shown="readerLimit"
          :total="objectLineage.readers.length"
          @more="readerLimit += PAGE_SIZE"
        />
      </template>

      <ul v-else-if="routineLineage" class="mt-3">
        <LineageRoutineItem :routine="routineLineage" role="self" :routine-stats-captured="true" />
      </ul>
    </template>
  </section>
</template>
