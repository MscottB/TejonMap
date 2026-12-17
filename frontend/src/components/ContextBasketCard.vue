<script setup lang="ts">
import { computed, ref } from 'vue'
import { Check, GitBranch, Plus, Search, Sparkles } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { useContextBasketStore } from '../stores/contextBasket'
import type {
  ContextRelationDiscoveryResult,
  ContextRelationEdge,
  ExportItemWeight,
  SearchResults,
} from '../types/api'
import ContextRelationsDrawer from './ContextRelationsDrawer.vue'

const props = defineProps<{
  quickQuery: string
  quickResults: SearchResults | null
  busy?: boolean
  itemWeights?: ExportItemWeight[]
  relationsDiscovery?: ContextRelationDiscoveryResult | null
  relationsLoading?: boolean
  relationsError?: string | null
}>()

const emit = defineEmits<{
  (e: 'update:quickQuery', value: string): void
  (e: 'quick-search'): void
  (e: 'expand-db', dbId: string): void
  (e: 'expand-fk'): void
  (e: 'expand-routines'): void
  (e: 'clear'): void
  (e: 'add-related-tables', items: Array<{ id: string; label: string }>): void
  (e: 'add-related-routines', items: Array<{ id: string; label: string }>): void
  (e: 'add-related-queries', items: Array<{ id: string; label: string }>): void
  (e: 'confirm-relation', edge: ContextRelationEdge): void
  (e: 'remove-virtual-relation', edge: ContextRelationEdge): void
  (e: 'dismiss-relation', edge: ContextRelationEdge): void
  (e: 'reset-dismissed'): void
  (e: 'refresh-relations'): void
}>()

const basket = useContextBasketStore()
const { t } = useI18n()

// A whole-database basket holds thousands of ids; render a slice per group and grow it on demand.
const CHIP_CAP = 60
const CHIP_STEP = 300
const chipFilter = ref('')
const chipLimits = ref<Record<string, number>>({})

const tokensById = computed(() => {
  const map = new Map<string, number>()
  for (const w of props.itemWeights ?? []) {
    map.set(w.id, w.estimated_tokens)
  }
  return map
})

const groups = computed(() => {
  const needle = chipFilter.value.trim().toLowerCase()
  return [
    {
      key: 'servers',
      item: 'server',
      title: t('context.chipsServers', { count: basket.serverIds.length }),
      ids: basket.serverIds,
      chip: 'bg-slate-200 text-tejon-navy',
      x: 'text-slate-600',
      remove: basket.removeServer,
      clear: () => {
        basket.serverIds = []
      },
    },
    {
      key: 'databases',
      item: 'database',
      title: t('context.chipsDatabases', { count: basket.databaseIds.length }),
      ids: basket.databaseIds,
      chip: 'bg-emerald-50 text-emerald-900',
      x: 'text-emerald-800',
      remove: basket.removeDatabase,
      clear: () => {
        basket.databaseIds = []
      },
    },
    {
      key: 'objects',
      item: 'object',
      title: t('context.chipsObjects', { count: basket.objectIds.length }),
      ids: basket.objectIds,
      chip: 'bg-slate-100 text-tejon-navy',
      x: 'text-slate-600',
      remove: basket.removeObject,
      clear: () => {
        basket.objectIds = []
      },
    },
    {
      key: 'routines',
      item: 'routine',
      title: t('context.chipsRoutines', { count: basket.routineIds.length }),
      ids: basket.routineIds,
      chip: 'bg-indigo-50 text-indigo-800',
      x: 'text-indigo-700',
      remove: basket.removeRoutine,
      clear: () => {
        basket.routineIds = []
      },
    },
    {
      key: 'links',
      item: 'link',
      title: t('context.chipsLinks', { count: basket.linkIds.length }),
      ids: basket.linkIds,
      chip: 'bg-amber-50 text-amber-900',
      x: 'text-amber-800',
      remove: basket.removeLink,
      clear: () => {
        basket.linkIds = []
      },
    },
    {
      key: 'queries',
      item: 'saved-query',
      title: `${t('context.savedQueriesGroup')} (${basket.savedQueryIds.length})`,
      ids: basket.savedQueryIds,
      chip: 'bg-teal-50 text-teal-900',
      x: 'text-teal-800',
      remove: basket.removeSavedQuery,
      clear: () => {
        basket.savedQueryIds = []
      },
    },
  ]
    .filter((g) => g.ids.length > 0)
    .map((g) => {
      const matches = needle
        ? g.ids.filter((id) => basket.labelFor(id).toLowerCase().includes(needle))
        : g.ids
      return { ...g, matches, visible: matches.slice(0, chipLimits.value[g.key] ?? CHIP_CAP) }
    })
})

const quickHits = computed(() => {
  const res = props.quickResults
  if (!res) return []
  const where = (h: { server_name: string; database_name: string }) =>
    [h.server_name, h.database_name].filter(Boolean).join(' / ')
  const name = (h: { schema_name: string; name: string }) =>
    h.schema_name ? `${h.schema_name}.${h.name}` : h.name
  return [
    ...(res.objects ?? []).map((o) => ({
      key: `o:${o.id}`,
      text: `${t('context.quickTablePrefix')} ${name(o)}`,
      where: where(o),
      added: basket.objectIds.includes(o.id),
      add: () => basket.addObject(o.id, name(o)),
    })),
    ...(res.routines ?? []).map((r) => ({
      key: `r:${r.id}`,
      text: `${t('context.quickRoutinePrefix')} ${name(r)}`,
      where: where(r),
      added: basket.routineIds.includes(r.id),
      add: () => basket.addRoutine(r.id, name(r)),
    })),
  ]
})
</script>

<template>
  <div class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="flex items-center justify-between">
      <h3 class="text-sm font-bold text-tejon-navy">
        {{ t('context.basketTitle', { count: basket.totalCount }) }}
      </h3>
      <button
        v-if="basket.totalCount > 0"
        type="button"
        data-testid="clear-basket-btn"
        class="text-xs text-slate-600 hover:text-red-700"
        @click="emit('clear')"
      >
        {{ t('context.clearBasket') }}
      </button>
    </div>

    <div class="flex gap-2">
      <input
        :value="quickQuery"
        type="text"
        data-testid="basket-quick-search"
        :aria-label="t('context.quickSearchPlaceholder')"
        :placeholder="t('context.quickSearchPlaceholder')"
        class="flex-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
        @input="emit('update:quickQuery', ($event.target as HTMLInputElement).value)"
        @keyup.enter="emit('quick-search')"
      />
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium hover:bg-slate-50"
        @click="emit('quick-search')"
      >
        <Search class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('common.search') }}
      </button>
    </div>

    <div
      v-if="quickResults"
      data-testid="basket-quick-results"
      class="max-h-56 space-y-1 overflow-y-auto rounded-lg border border-slate-100 bg-slate-50 p-2 text-xs"
    >
      <p v-if="quickHits.length === 0" class="px-2 py-1 text-slate-500">
        {{ t('context.quickNoResults') }}
      </p>
      <button
        v-for="hit in quickHits.slice(0, CHIP_CAP)"
        :key="hit.key"
        type="button"
        :aria-pressed="hit.added"
        class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left hover:bg-emerald-50"
        @click="hit.add()"
      >
        <span class="min-w-0">
          <span class="block truncate">{{ hit.text }}</span>
          <span v-if="hit.where" class="block truncate text-[10px] text-slate-500">{{ hit.where }}</span>
        </span>
        <Check v-if="hit.added" class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" aria-hidden="true" />
        <Plus v-else class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" aria-hidden="true" />
      </button>
      <p v-if="quickHits.length > CHIP_CAP" class="px-2 py-1 text-[11px] text-slate-500">
        {{ t('context.quickCapNotice', { shown: CHIP_CAP, total: quickHits.length }) }}
      </p>
    </div>

    <p
      v-if="basket.totalCount === 0"
      data-testid="basket-empty"
      class="rounded-lg border border-dashed border-slate-200 bg-slate-50 px-3 py-2 text-xs text-slate-500"
    >
      {{ t('context.basketEmpty') }}
    </p>

    <input
      v-if="basket.totalCount > 10"
      v-model="chipFilter"
      type="text"
      data-testid="basket-chip-filter"
      :aria-label="t('context.basketFilterPlaceholder')"
      :placeholder="t('context.basketFilterPlaceholder')"
      class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
    />

    <div class="space-y-2 text-xs">
      <div v-for="g in groups" :key="g.key" :data-testid="`basket-chips-${g.key}`" class="space-y-1">
        <p class="flex items-center justify-between gap-2 font-semibold text-slate-600">
          <span>{{ g.title }}</span>
          <button
            v-if="g.ids.length > 1"
            type="button"
            :data-testid="`clear-group-${g.key}`"
            :aria-label="t('context.clearGroupAria', { label: g.title })"
            class="font-normal text-slate-500 hover:text-red-700"
            @click="g.clear()"
          >
            {{ t('context.clearGroup') }}
          </button>
        </p>
        <div class="flex flex-wrap gap-1.5">
          <span
            v-for="id in g.visible"
            :key="id"
            class="inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 font-medium"
            :class="g.chip"
          >
            {{ basket.labelFor(id) }}
            <span
              v-if="tokensById.has(id)"
              :data-testid="`chip-tokens-${id}`"
              class="text-[10px] font-normal opacity-75"
            >
              ~{{ tokensById.get(id) }} tok
            </span>
            <button
              v-if="g.key === 'databases'"
              type="button"
              :data-testid="`expand-db-${id}`"
              :disabled="busy"
              :title="t('context.expandDbTooltip')"
              :aria-label="t('context.expandDbAria', { label: basket.labelFor(id) })"
              class="ml-0.5 rounded px-1 font-bold text-emerald-800 hover:bg-emerald-200 disabled:opacity-45"
              @click="emit('expand-db', id)"
            >
              +
            </button>
            <button
              type="button"
              :data-testid="`remove-${g.item}-${id}`"
              :aria-label="t('context.removeItemAria', { label: basket.labelFor(id) })"
              class="hover:text-red-700"
              :class="g.x"
              @click="g.remove(id)"
            >
              ×
            </button>
          </span>
          <button
            v-if="g.matches.length > g.visible.length"
            type="button"
            :data-testid="`show-more-${g.key}`"
            class="rounded-full border border-slate-300 bg-white px-2.5 py-0.5 font-semibold text-slate-600 hover:bg-slate-50"
            @click="chipLimits[g.key] = g.visible.length + CHIP_STEP"
          >
            {{ t('context.chipsShowMore', { count: g.matches.length - g.visible.length }) }}
          </button>
        </div>
      </div>
    </div>

    <ContextRelationsDrawer
      :discovery="relationsDiscovery ?? null"
      :loading="Boolean(relationsLoading)"
      :busy="busy"
      :error="relationsError ?? null"
      :has-selection="basket.objectIds.length > 0 || basket.routineIds.length > 0"
      @add-tables="emit('add-related-tables', $event)"
      @add-routines="emit('add-related-routines', $event)"
      @add-queries="emit('add-related-queries', $event)"
      @confirm-relation="emit('confirm-relation', $event)"
      @remove-virtual-relation="emit('remove-virtual-relation', $event)"
      @dismiss-relation="emit('dismiss-relation', $event)"
      @reset-dismissed="emit('reset-dismissed')"
      @refresh="emit('refresh-relations')"
    />

    <div class="flex flex-col gap-2 border-t border-slate-200 pt-3 text-xs">
      <button
        type="button"
        data-testid="expand-fk-btn"
        :disabled="busy || basket.objectIds.length === 0"
        :title="basket.objectIds.length === 0 ? t('context.expandNeedsTables') : undefined"
        class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50 disabled:opacity-45"
        @click="emit('expand-fk')"
      >
        <GitBranch class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('context.expandFkBtn') }}
      </button>
      <button
        type="button"
        data-testid="expand-routines-btn"
        :disabled="busy || basket.objectIds.length === 0"
        :title="basket.objectIds.length === 0 ? t('context.expandNeedsTables') : undefined"
        class="inline-flex items-center justify-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 font-semibold text-tejon-navy hover:bg-slate-50 disabled:opacity-45"
        @click="emit('expand-routines')"
      >
        <Sparkles class="h-3.5 w-3.5" aria-hidden="true" />
        {{ t('context.expandRoutinesBtn') }}
      </button>
    </div>
  </div>
</template>
