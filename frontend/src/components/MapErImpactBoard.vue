<script setup lang="ts">
import { computed, ref } from 'vue'
import { Plus, Search, Sparkles, X } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { GraphEdge, GraphNode } from '../types/api'
import { buildErImpactBuckets, type ErImpactItem } from '../utils/erViews'

const props = defineProps<{
  nodes: GraphNode[]
  edges: GraphEdge[]
  selectedObjectIds: string[]
  selectedNodeId: string | null
  /** FK relations in the whole database; undefined when the database totals are unknown. */
  databaseFkCount?: number
}>()

const MAX_CARDS_PER_COLUMN = 100

const emit = defineEmits<{
  (e: 'select-node', node: GraphNode): void
  (e: 'add-focus-object', node: GraphNode): void
  (e: 'remove-focus-object', id: string): void
  (e: 'add-object-basket', id: string, label: string): void
}>()

const { t } = useI18n()
const filterText = ref('')

const rawBuckets = computed(() =>
  buildErImpactBuckets(props.nodes, props.edges, props.selectedObjectIds)
)

function filterList(items: ErImpactItem[]): ErImpactItem[] {
  const needle = filterText.value.trim().toLowerCase()
  if (!needle) return items
  return items.filter(
    (item) =>
      item.label.toLowerCase().includes(needle) ||
      item.pkColumns.some((pk) => pk.toLowerCase().includes(needle))
  )
}

const incomingItems = computed(() => filterList(rawBuckets.value.incoming))
const focusedItems = computed(() => filterList(rawBuckets.value.focused))
const outgoingItems = computed(() => filterList(rawBuckets.value.outgoing))

function formatRows(count: number): string {
  if (count <= 0) return ''
  if (count >= 1_000_000) return `${(count / 1_000_000).toFixed(1)}M`
  if (count >= 1_000) return `${(count / 1_000).toFixed(1)}k`
  return String(count)
}
</script>

<template>
  <div data-testid="er-impact-board" class="flex h-full min-h-0 flex-col bg-slate-50/40">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 bg-white px-3 py-2 text-xs">
      <div class="relative">
        <Search class="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
        <input
          v-model="filterText"
          type="text"
          data-testid="er-impact-filter"
          :placeholder="t('map.erImpactFilterPlaceholder')"
          class="w-60 rounded-md border border-slate-300 bg-white py-1 pl-7 pr-2 text-[11px] focus:border-tejon-emerald focus:outline-none sm:w-72"
        />
      </div>
      <div class="flex items-center gap-3 text-[11px] text-slate-500">
        <span>{{ t('map.erImpactIncomingTitle') }}: <strong>{{ incomingItems.length }}</strong></span>
        <span>{{ t('map.erImpactFocusedTitle') }}: <strong>{{ focusedItems.length }}</strong></span>
        <span>{{ t('map.erImpactOutgoingTitle') }}: <strong>{{ outgoingItems.length }}</strong></span>
      </div>
    </div>

    <p
      v-if="edges.length === 0 && databaseFkCount !== undefined"
      data-testid="er-impact-no-fk"
      class="border-b border-amber-200 bg-amber-50 px-3 py-1.5 text-[11px] font-medium text-amber-900"
    >
      {{ databaseFkCount === 0 ? t('map.erNoFkInDatabase') : t('map.erNoFkInSelection', { fks: databaseFkCount }) }}
    </p>

    <div class="grid min-h-0 flex-1 grid-cols-1 gap-3 overflow-hidden p-3 md:grid-cols-3">
      <!-- Column 1: Incoming (child tables pointing into focused tables) -->
      <div
        data-testid="er-impact-col-incoming"
        class="flex min-h-0 flex-col rounded-xl border border-sky-200/80 bg-white shadow-sm"
      >
        <div class="border-b border-sky-100 bg-sky-50/70 px-3 py-2">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-xs font-bold text-sky-900">{{ t('map.erImpactIncomingTitle') }}</h3>
            <span class="rounded-full bg-sky-100 px-2 py-0.5 text-[10px] font-bold text-sky-800">
              {{ incomingItems.length }}
            </span>
          </div>
          <p class="mt-0.5 text-[10px] text-sky-700/80">{{ t('map.erImpactIncomingHint') }}</p>
        </div>

        <div class="min-h-0 flex-1 space-y-2 overflow-y-auto p-2.5">
          <p v-if="incomingItems.length === 0" class="py-4 text-center text-[11px] text-slate-400">
            {{ t('map.erImpactEmptyCol') }}
          </p>
          <p v-if="incomingItems.length > MAX_CARDS_PER_COLUMN" class="text-center text-[10px] font-medium text-slate-500">
            {{ t('map.erImpactShowingCap', { shown: MAX_CARDS_PER_COLUMN, total: incomingItems.length }) }}
          </p>
          <div
            v-for="item in incomingItems.slice(0, MAX_CARDS_PER_COLUMN)"
            :key="item.id"
            :data-testid="`er-impact-card-in-${item.id}`"
            class="cursor-pointer rounded-lg border p-2.5 text-xs transition"
            :class="
              selectedNodeId === item.id
                ? 'border-tejon-emerald bg-emerald-50/50 ring-1 ring-tejon-emerald/30'
                : 'border-slate-200 bg-white hover:border-sky-400'
            "
            @click="emit('select-node', item.node)"
          >
            <div class="flex items-start justify-between gap-2">
              <p class="truncate text-xs" :title="item.label">
                <span v-if="item.schema" class="text-slate-400">{{ item.schema }}.</span>
                <strong class="text-tejon-navy">{{ item.name }}</strong>
              </p>
              <div class="flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  :data-testid="`er-impact-focus-${item.id}`"
                  class="inline-flex items-center gap-0.5 rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-semibold text-slate-700 hover:border-tejon-emerald hover:bg-emerald-50 hover:text-tejon-emerald-dark"
                  @click.stop="emit('add-focus-object', item.node)"
                >
                  <Plus class="h-2.5 w-2.5" />
                  {{ t('map.erImpactAddFocus') }}
                </button>
                <button
                  type="button"
                  :title="t('map.erImpactAddBasket')"
                  class="rounded border border-slate-200 bg-slate-50 p-1 text-slate-500 hover:border-tejon-emerald hover:text-tejon-emerald-dark"
                  @click.stop="emit('add-object-basket', item.id, item.label)"
                >
                  <Sparkles class="h-3 w-3" />
                </button>
              </div>
            </div>
            <div class="mt-1.5 flex flex-wrap items-center gap-1 text-[10px]">
              <span
                v-for="pk in item.pkColumns.slice(0, 2)"
                :key="pk"
                class="rounded bg-amber-50 px-1.5 py-0.5 font-mono font-semibold text-amber-800"
              >
                PK {{ pk }}
              </span>
              <span class="rounded bg-slate-100 px-1.5 py-0.5 text-slate-600">
                {{ t('map.erColumnCount', { count: item.columnCount }) }}
              </span>
              <span v-if="formatRows(item.rowEstimate)" class="rounded bg-slate-100 px-1.5 py-0.5 text-slate-500">
                {{ t('map.erRowsCompact', { count: formatRows(item.rowEstimate) }) }}
              </span>
              <span class="ml-auto font-mono text-slate-500">←{{ item.incomingCount }} / →{{ item.outgoingCount }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Column 2: Focused tables -->
      <div
        data-testid="er-impact-col-focused"
        class="flex min-h-0 flex-col rounded-xl border border-tejon-emerald/50 bg-white shadow-sm"
      >
        <div class="border-b border-emerald-100 bg-emerald-50/70 px-3 py-2">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-xs font-bold text-tejon-navy">{{ t('map.erImpactFocusedTitle') }}</h3>
            <span class="rounded-full bg-tejon-emerald-dark px-2 py-0.5 text-[10px] font-bold text-white">
              {{ focusedItems.length }}
            </span>
          </div>
          <p class="mt-0.5 text-[10px] text-emerald-800/80">{{ t('map.erImpactFocusedHint') }}</p>
        </div>

        <div class="min-h-0 flex-1 space-y-2 overflow-y-auto p-2.5">
          <p v-if="focusedItems.length === 0" class="py-4 text-center text-[11px] text-slate-400">
            {{ t('map.erImpactEmptyCol') }}
          </p>
          <p v-if="focusedItems.length > MAX_CARDS_PER_COLUMN" class="text-center text-[10px] font-medium text-slate-500">
            {{ t('map.erImpactShowingCap', { shown: MAX_CARDS_PER_COLUMN, total: focusedItems.length }) }}
          </p>
          <div
            v-for="item in focusedItems.slice(0, MAX_CARDS_PER_COLUMN)"
            :key="item.id"
            :data-testid="`er-impact-card-focus-${item.id}`"
            class="cursor-pointer rounded-lg border p-2.5 text-xs transition"
            :class="
              selectedNodeId === item.id
                ? 'border-tejon-emerald bg-emerald-50/60 ring-2 ring-tejon-emerald/30'
                : 'border-emerald-200 bg-emerald-50/20 hover:border-tejon-emerald'
            "
            @click="emit('select-node', item.node)"
          >
            <div class="flex items-start justify-between gap-2">
              <p class="truncate text-xs" :title="item.label">
                <span v-if="item.schema" class="text-slate-400">{{ item.schema }}.</span>
                <strong class="text-tejon-navy">{{ item.name }}</strong>
              </p>
              <div class="flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  :data-testid="`er-impact-remove-${item.id}`"
                  class="inline-flex items-center gap-0.5 rounded border border-slate-200 bg-white px-1.5 py-0.5 text-[10px] font-semibold text-slate-600 hover:border-red-300 hover:bg-red-50 hover:text-red-700"
                  @click.stop="emit('remove-focus-object', item.id)"
                >
                  <X class="h-2.5 w-2.5" />
                  {{ t('map.erImpactRemoveFocus') }}
                </button>
                <button
                  type="button"
                  :title="t('map.erImpactAddBasket')"
                  class="rounded border border-slate-200 bg-white p-1 text-slate-500 hover:border-tejon-emerald hover:text-tejon-emerald-dark"
                  @click.stop="emit('add-object-basket', item.id, item.label)"
                >
                  <Sparkles class="h-3 w-3" />
                </button>
              </div>
            </div>
            <div class="mt-1.5 flex flex-wrap items-center gap-1 text-[10px]">
              <span
                v-for="pk in item.pkColumns.slice(0, 2)"
                :key="pk"
                class="rounded bg-amber-50 px-1.5 py-0.5 font-mono font-semibold text-amber-800"
              >
                PK {{ pk }}
              </span>
              <span class="rounded bg-white px-1.5 py-0.5 text-slate-600">
                {{ t('map.erColumnCount', { count: item.columnCount }) }}
              </span>
              <span v-if="formatRows(item.rowEstimate)" class="rounded bg-white px-1.5 py-0.5 text-slate-500">
                {{ t('map.erRowsCompact', { count: formatRows(item.rowEstimate) }) }}
              </span>
              <span class="ml-auto font-mono text-slate-600">←{{ item.incomingCount }} / →{{ item.outgoingCount }}</span>
            </div>
          </div>
        </div>
      </div>

      <!-- Column 3: Outgoing (parent/lookup tables referenced by focused tables) -->
      <div
        data-testid="er-impact-col-outgoing"
        class="flex min-h-0 flex-col rounded-xl border border-indigo-200/80 bg-white shadow-sm"
      >
        <div class="border-b border-indigo-100 bg-indigo-50/70 px-3 py-2">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-xs font-bold text-indigo-900">{{ t('map.erImpactOutgoingTitle') }}</h3>
            <span class="rounded-full bg-indigo-100 px-2 py-0.5 text-[10px] font-bold text-indigo-800">
              {{ outgoingItems.length }}
            </span>
          </div>
          <p class="mt-0.5 text-[10px] text-indigo-700/80">{{ t('map.erImpactOutgoingHint') }}</p>
        </div>

        <div class="min-h-0 flex-1 space-y-2 overflow-y-auto p-2.5">
          <p v-if="outgoingItems.length === 0" class="py-4 text-center text-[11px] text-slate-400">
            {{ t('map.erImpactEmptyCol') }}
          </p>
          <p v-if="outgoingItems.length > MAX_CARDS_PER_COLUMN" class="text-center text-[10px] font-medium text-slate-500">
            {{ t('map.erImpactShowingCap', { shown: MAX_CARDS_PER_COLUMN, total: outgoingItems.length }) }}
          </p>
          <div
            v-for="item in outgoingItems.slice(0, MAX_CARDS_PER_COLUMN)"
            :key="item.id"
            :data-testid="`er-impact-card-out-${item.id}`"
            class="cursor-pointer rounded-lg border p-2.5 text-xs transition"
            :class="
              selectedNodeId === item.id
                ? 'border-tejon-emerald bg-emerald-50/50 ring-1 ring-tejon-emerald/30'
                : 'border-slate-200 bg-white hover:border-indigo-400'
            "
            @click="emit('select-node', item.node)"
          >
            <div class="flex items-start justify-between gap-2">
              <p class="truncate text-xs" :title="item.label">
                <span v-if="item.schema" class="text-slate-400">{{ item.schema }}.</span>
                <strong class="text-tejon-navy">{{ item.name }}</strong>
              </p>
              <div class="flex shrink-0 items-center gap-1">
                <button
                  type="button"
                  :data-testid="`er-impact-focus-${item.id}`"
                  class="inline-flex items-center gap-0.5 rounded border border-slate-200 bg-slate-50 px-1.5 py-0.5 text-[10px] font-semibold text-slate-700 hover:border-tejon-emerald hover:bg-emerald-50 hover:text-tejon-emerald-dark"
                  @click.stop="emit('add-focus-object', item.node)"
                >
                  <Plus class="h-2.5 w-2.5" />
                  {{ t('map.erImpactAddFocus') }}
                </button>
                <button
                  type="button"
                  :title="t('map.erImpactAddBasket')"
                  class="rounded border border-slate-200 bg-slate-50 p-1 text-slate-500 hover:border-tejon-emerald hover:text-tejon-emerald-dark"
                  @click.stop="emit('add-object-basket', item.id, item.label)"
                >
                  <Sparkles class="h-3 w-3" />
                </button>
              </div>
            </div>
            <div class="mt-1.5 flex flex-wrap items-center gap-1 text-[10px]">
              <span
                v-for="pk in item.pkColumns.slice(0, 2)"
                :key="pk"
                class="rounded bg-amber-50 px-1.5 py-0.5 font-mono font-semibold text-amber-800"
              >
                PK {{ pk }}
              </span>
              <span class="rounded bg-slate-100 px-1.5 py-0.5 text-slate-600">
                {{ t('map.erColumnCount', { count: item.columnCount }) }}
              </span>
              <span v-if="formatRows(item.rowEstimate)" class="rounded bg-slate-100 px-1.5 py-0.5 text-slate-500">
                {{ t('map.erRowsCompact', { count: formatRows(item.rowEstimate) }) }}
              </span>
              <span class="ml-auto font-mono text-slate-500">←{{ item.incomingCount }} / →{{ item.outgoingCount }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
