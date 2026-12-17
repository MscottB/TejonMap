<script setup lang="ts">
import { AlertTriangle, AppWindow, GitFork, Lock, Network, Repeat, Sparkles } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { useAppStore, type MapCascadeIntent } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { getApi, type CascadeDirection, type CascadeNode, type CascadeResult } from '../types/api'
import { describeFrequency } from '../utils/activity'
import {
  buildCascadeStepGroups,
  cascadeEdgeMeta,
  cascadeNodeDisplayName,
  collectCascadeBasketItems,
  formatCascadeTruncatedReason,
} from '../utils/cascadeGraph'

const props = defineProps<{
  rootKind: 'object' | 'routine'
  rootId: string
  rootLabel?: string
  databaseId?: string
  databaseName?: string
}>()

const emit = defineEmits<{
  (e: 'open-object', id: string): void
  (e: 'open-routine', id: string, ctx: { databaseId: string; databaseName: string }): void
  (e: 'open-map', intent: MapCascadeIntent): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const basket = useContextBasketStore()

function appCritClass(crit: string): string {
  switch (crit) {
    case 'critical':
      return 'border-red-300 bg-red-50 text-red-900 hover:bg-red-100'
    case 'high':
      return 'border-amber-300 bg-amber-50 text-amber-900 hover:bg-amber-100'
    default:
      return 'border-indigo-200 bg-indigo-50 text-indigo-900 hover:bg-indigo-100'
  }
}

function scopeLabel(scope: string): string {
  if (scope === 'direct') return t('cascade.scope_direct')
  if (scope === 'database') return t('cascade.scope_database')
  if (scope === 'server') return t('cascade.scope_server')
  return scope
}

const direction = ref<CascadeDirection>('downstream')
const maxDepth = ref<number>(4)
const writesOnly = ref<boolean>(true)

const loading = ref(false)
const error = ref('')
const result = ref<CascadeResult | null>(null)
const basketNotice = ref('')
let seq = 0

async function loadCascade(): Promise<void> {
  const fn = getApi().getExecutionCascade
  if (typeof fn !== 'function' || !props.rootId) return
  const current = ++seq
  loading.value = true
  error.value = ''
  basketNotice.value = ''
  try {
    const res = await fn({
      root_kind: props.rootKind,
      root_id: props.rootId,
      direction: direction.value,
      max_depth: maxDepth.value,
      writes_only: writesOnly.value,
      max_nodes: 120,
    })
    if (current === seq) result.value = res
  } catch (e) {
    if (current === seq) {
      result.value = null
      error.value = e instanceof Error ? e.message : String(e)
    }
  } finally {
    if (current === seq) loading.value = false
  }
}

watch(
  () => [props.rootKind, props.rootId, direction.value, maxDepth.value, writesOnly.value],
  () => {
    void loadCascade()
  },
  { immediate: true }
)

const breakdown = computed(() =>
  result.value ? buildCascadeStepGroups(result.value) : { root: null, downstream: [], upstream: [], cycleEdges: [] }
)

const hasSteps = computed(
  () => breakdown.value.downstream.length > 0 || breakdown.value.upstream.length > 0
)

const nodeMap = computed(() => {
  const m = new Map<string, CascadeNode>()
  for (const n of result.value?.nodes ?? []) m.set(n.id, n)
  return m
})

function openNode(node: CascadeNode): void {
  if (!node.entity_id) return
  if (node.kind === 'object') {
    emit('open-object', node.entity_id)
  } else if (node.kind === 'routine') {
    emit('open-routine', node.entity_id, {
      databaseId: node.database_id,
      databaseName: node.database_name,
    })
  }
}

function sendChainToBasket(): void {
  if (!result.value) return
  const collected = collectCascadeBasketItems(result.value)
  if (collected.objectIds.length > 0) {
    basket.addObjects(collected.objectIds, collected.labels)
  }
  if (collected.routineIds.length > 0) {
    basket.addRoutines(collected.routineIds, collected.labels)
  }
  basketNotice.value = t('cascade.basketAdded', {
    objects: collected.objectIds.length,
    routines: collected.routineIds.length,
  })
}

function openInMap(): void {
  emit('open-map', {
    rootKind: props.rootKind,
    rootId: props.rootId,
    rootLabel: props.rootLabel,
    databaseId: props.databaseId,
    databaseName: props.databaseName,
    direction: direction.value,
    writesOnly: writesOnly.value,
  })
}
</script>

<template>
  <div class="mt-3 space-y-3 text-xs" data-testid="cascade-chain-panel">
    <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50/80 p-2.5">
      <div class="flex flex-wrap items-center gap-2">
        <div class="inline-flex overflow-hidden rounded-md border border-slate-300 bg-white text-[11px]" role="group">
          <button
            v-for="dir in (['downstream', 'upstream', 'both'] as const)"
            :key="dir"
            type="button"
            :data-testid="`cascade-dir-${dir}`"
            class="px-2.5 py-1 font-semibold transition"
            :class="direction === dir ? 'bg-tejon-navy text-white' : 'text-slate-700 hover:bg-slate-100'"
            :aria-pressed="direction === dir"
            @click="direction = dir"
          >
            {{ t(`cascade.dir.${dir}`) }}
          </button>
        </div>

        <label class="inline-flex items-center gap-1.5 text-[11px] font-medium text-slate-700">
          <span>{{ t('cascade.depthLabel') }}</span>
          <select
            v-model.number="maxDepth"
            data-testid="cascade-depth-select"
            class="rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-tejon-navy"
          >
            <option v-for="d in [1, 2, 3, 4, 5, 6]" :key="d" :value="d">{{ d }}</option>
          </select>
        </label>

        <label class="inline-flex cursor-pointer items-center gap-1.5 text-[11px] font-medium text-slate-700">
          <input
            v-model="writesOnly"
            type="checkbox"
            data-testid="cascade-writes-only"
            class="rounded border-slate-300 text-tejon-emerald focus:ring-tejon-emerald"
          />
          <span>{{ t('cascade.writesOnlyLabel') }}</span>
        </label>
      </div>

      <div class="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          data-testid="cascade-open-map-btn"
          class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-100"
          @click="openInMap"
        >
          <Network class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          {{ t('cascade.openMapBtn') }}
        </button>
        <button
          type="button"
          data-testid="cascade-send-basket-btn"
          :disabled="!result || result.nodes.length === 0"
          class="inline-flex items-center gap-1 rounded-md bg-tejon-emerald-dark px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
          @click="sendChainToBasket"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('cascade.sendBasketBtn') }}
        </button>
      </div>
    </div>

    <p
      v-if="basketNotice"
      data-testid="cascade-basket-notice"
      class="rounded-md border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-[11px] font-medium text-emerald-900"
    >
      {{ basketNotice }}
    </p>

    <p v-if="loading" class="text-slate-500">{{ t('lineage.loading') }}</p>
    <p v-else-if="error" role="alert" class="break-words text-red-700">{{ error }}</p>

    <template v-else-if="result">
      <div class="flex flex-wrap items-center gap-1.5 text-[11px]" data-testid="cascade-summary-bar">
        <span class="rounded-full bg-emerald-50 px-2 py-0.5 font-semibold text-emerald-900 ring-1 ring-emerald-200">
          {{ t('cascade.summary.tables', { count: result.summary.tables_affected }) }}
        </span>
        <span class="rounded-full bg-amber-50 px-2 py-0.5 font-semibold text-amber-900 ring-1 ring-amber-200">
          {{ t('cascade.summary.triggers', { count: result.summary.triggers_hit }) }}
        </span>
        <span class="rounded-full bg-indigo-50 px-2 py-0.5 font-semibold text-indigo-900 ring-1 ring-indigo-200">
          {{ t('cascade.summary.routines', { count: result.summary.routines_hit }) }}
        </span>
        <span
          v-if="result.summary.cross_db_hops > 0"
          class="rounded-full bg-sky-50 px-2 py-0.5 font-semibold text-sky-900 ring-1 ring-sky-200"
        >
          {{ t('cascade.summary.crossDb', { count: result.summary.cross_db_hops }) }}
        </span>
        <span class="rounded-full bg-slate-100 px-2 py-0.5 font-medium text-slate-700">
          {{ t('cascade.summary.depth', { count: result.summary.max_depth_reached }) }}
        </span>
      </div>

      <div
        v-if="result.impacted_apps && result.impacted_apps.length > 0"
        data-testid="cascade-impacted-apps"
        class="rounded-lg border border-indigo-200 bg-indigo-50/50 px-2.5 py-2 text-[11px]"
      >
        <p class="mb-1.5 flex items-center gap-1.5 font-bold text-tejon-navy">
          <AppWindow class="h-3.5 w-3.5 text-indigo-600" />
          {{ t('cascade.impactedAppsTitle', { count: result.impacted_apps.length }) }}
        </p>
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            v-for="app in result.impacted_apps"
            :key="app.id"
            type="button"
            :data-testid="`cascade-impacted-app-${app.id}`"
            class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-semibold transition"
            :class="appCritClass(app.criticality)"
            :title="app.matched_nodes.join(', ')"
            @click="appStore.openApplication(app.id)"
          >
            <span>{{ app.name }}</span>
            <span class="text-[10px] opacity-75">· {{ scopeLabel(app.match_scope) }}</span>
          </button>
        </div>
      </div>

      <div
        v-if="
          result.summary.dynamic_sql_count > 0 ||
          result.summary.encrypted_count > 0 ||
          result.summary.cycles_detected > 0 ||
          result.summary.truncated
        "
        class="space-y-1 text-[11px]"
        data-testid="cascade-warnings"
      >
        <p
          v-if="result.summary.dynamic_sql_count > 0"
          class="flex items-center gap-1.5 rounded border border-amber-200 bg-amber-50 px-2.5 py-1 text-amber-900"
        >
          <AlertTriangle class="h-3.5 w-3.5 shrink-0" />
          {{ t('cascade.warn.dynamicSql', { count: result.summary.dynamic_sql_count }) }}
        </p>
        <p
          v-if="result.summary.encrypted_count > 0"
          class="flex items-center gap-1.5 rounded border border-amber-200 bg-amber-50 px-2.5 py-1 text-amber-900"
        >
          <Lock class="h-3.5 w-3.5 shrink-0" />
          {{ t('cascade.warn.encrypted', { count: result.summary.encrypted_count }) }}
        </p>
        <p
          v-if="result.summary.cycles_detected > 0"
          class="flex items-center gap-1.5 rounded border border-purple-200 bg-purple-50 px-2.5 py-1 text-purple-900"
        >
          <Repeat class="h-3.5 w-3.5 shrink-0" />
          {{ t('cascade.warn.cycles', { count: result.summary.cycles_detected }) }}
        </p>
        <p
          v-if="result.summary.truncated"
          data-testid="cascade-truncated-warning"
          class="rounded border border-amber-200 bg-amber-50 px-2.5 py-1 text-amber-900"
        >
          {{ formatCascadeTruncatedReason(result.truncated_reason, t) }}
        </p>
      </div>

      <p
        v-if="!hasSteps"
        data-testid="cascade-empty"
        class="rounded-lg border border-dashed border-slate-200 bg-slate-50/70 px-3 py-3 text-slate-500"
      >
        {{ writesOnly ? t('cascade.emptyWritesOnly') : t('cascade.emptyAll') }}
      </p>

      <div v-else class="space-y-4">
        <div
          v-for="section in [
            { key: 'downstream', groups: breakdown.downstream, title: t('cascade.section.downstream') },
            { key: 'upstream', groups: breakdown.upstream, title: t('cascade.section.upstream') },
          ].filter((s) => s.groups.length > 0)"
          :key="section.key"
          class="space-y-2.5"
        >
          <h4 class="flex items-center gap-1.5 text-[11px] font-bold uppercase tracking-wide text-slate-600">
            <GitFork class="h-3.5 w-3.5 text-tejon-emerald-dark" />
            {{ section.title }}
          </h4>

          <div
            v-for="group in section.groups"
            :key="`${group.direction}-${group.hop}`"
            class="rounded-lg border border-slate-200 bg-slate-50/50 p-2.5"
            :data-testid="`cascade-hop-${group.direction}-${group.hop}`"
          >
            <p class="mb-2 text-[11px] font-bold text-tejon-navy">
              {{ t('cascade.hopLabel', { hop: group.hop, count: group.items.length }) }}
            </p>
            <ul class="space-y-1.5">
              <li
                v-for="item in group.items"
                :key="item.node.id"
                class="rounded-md border border-slate-200 bg-white p-2"
                :data-testid="`cascade-step-node-${item.node.id}`"
              >
                <div class="flex flex-wrap items-center gap-1.5">
                  <template v-for="(lnk, idx) in item.links" :key="`${lnk.edge.id}-${idx}`">
                    <span
                      class="rounded border px-1.5 py-0.5 text-[10px] font-bold uppercase"
                      :class="cascadeEdgeMeta(lnk.edge.edge_kind).badgeClass"
                    >
                      {{ t(cascadeEdgeMeta(lnk.edge.edge_kind).labelKey) }}
                    </span>
                    <span
                      v-if="lnk.edge.is_cycle"
                      class="rounded bg-purple-100 px-1.5 py-0.5 text-[10px] font-bold text-purple-900"
                    >
                      {{ t('cascade.cycleBadge') }}
                    </span>
                  </template>

                  <button
                    v-if="item.node.kind !== 'external' && item.node.entity_id"
                    type="button"
                    class="break-all text-left font-mono font-semibold text-tejon-emerald-dark hover:underline"
                    @click="openNode(item.node)"
                  >
                    {{ cascadeNodeDisplayName(item.node) }}
                  </button>
                  <span v-else class="break-all font-mono font-semibold text-slate-600">
                    {{ cascadeNodeDisplayName(item.node) }}
                  </span>

                  <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-slate-600">
                    {{ item.node.sub_type || item.node.kind }}
                  </span>

                  <span
                    v-if="item.node.trigger_event"
                    class="rounded border border-amber-300 bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
                  >
                    {{ item.node.trigger_event }}
                  </span>

                  <span
                    v-if="item.node.cross_db"
                    class="rounded bg-sky-100 px-1.5 py-0.5 text-[10px] font-semibold text-sky-900"
                  >
                    {{ t('lineage.otherDatabase', { db: item.node.database_name }) }}
                  </span>

                  <span
                    v-if="item.node.has_dynamic_sql"
                    class="rounded border border-amber-300 bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
                  >
                    {{ t('lineage.dynamicSqlBadge') }}
                  </span>

                  <span
                    v-if="item.node.is_encrypted"
                    class="rounded border border-slate-300 bg-slate-100 px-1.5 py-0.5 text-[10px] font-semibold text-slate-700"
                  >
                    {{ t('cascade.encryptedBadge') }}
                  </span>

                  <button
                    v-for="appRef in item.node.applications ?? []"
                    :key="appRef.id"
                    type="button"
                    :data-testid="`cascade-node-app-${item.node.id}-${appRef.id}`"
                    class="inline-flex items-center gap-1 rounded-full border px-1.5 py-0.5 text-[10px] font-semibold transition"
                    :class="appCritClass(appRef.criticality)"
                    @click="appStore.openApplication(appRef.id)"
                  >
                    <AppWindow class="h-2.5 w-2.5" />
                    {{ appRef.name }}
                  </button>
                </div>

                <p v-if="item.links.length > 0" class="mt-1 text-[11px] text-slate-500">
                  {{
                    group.direction === 'downstream'
                      ? t('cascade.fromPeers', {
                          peers: item.links
                            .map((l) => (l.peer ? cascadeNodeDisplayName(l.peer, true) : l.edge.source))
                            .join(', '),
                        })
                      : t('cascade.toPeers', {
                          peers: item.links
                            .map((l) => (l.peer ? cascadeNodeDisplayName(l.peer, true) : l.edge.target))
                            .join(', '),
                        })
                  }}
                </p>

                <p v-if="item.node.activity" class="mt-0.5 text-[11px] text-slate-600">
                  <span class="font-semibold">{{ t('lineage.runs') }}</span>
                  {{ describeFrequency(item.node.activity, t) }}
                </p>
              </li>
            </ul>
          </div>
        </div>

        <div
          v-if="breakdown.cycleEdges.length > 0"
          class="rounded-lg border border-purple-200 bg-purple-50/70 p-2.5 text-[11px] text-purple-950"
          data-testid="cascade-cycle-list"
        >
          <p class="font-bold">{{ t('cascade.cyclesDetectedTitle') }}</p>
          <ul class="mt-1 space-y-0.5 font-mono">
            <li v-for="ce in breakdown.cycleEdges" :key="ce.id">
              {{ nodeMap.get(ce.source) ? cascadeNodeDisplayName(nodeMap.get(ce.source)!, true) : ce.source }}
              → [{{ t(cascadeEdgeMeta(ce.edge_kind).labelKey) }}] →
              {{ nodeMap.get(ce.target) ? cascadeNodeDisplayName(nodeMap.get(ce.target)!, true) : ce.target }}
            </li>
          </ul>
        </div>
      </div>
    </template>
  </div>
</template>
