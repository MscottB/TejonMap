<script setup lang="ts">
import { computed } from 'vue'
import { Handle, Position } from '@vue-flow/core'
import { MoreVertical } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import { extractServerDatabases, type LayoutDirection } from '../utils/graphLayout'
import type { ErCardDensity } from '../utils/erViews'
import type { ColumnRecord, GraphNode } from '../types/api'

const props = defineProps<{
  node: GraphNode
  level: 1 | 2 | 3
  direction: LayoutDirection
  selected: boolean
  menuOpen: boolean
  erDensity?: ErCardDensity
  fkColumns?: string[]
}>()

const emit = defineEmits<{
  (e: 'select', node: GraphNode): void
  (e: 'dblclick', event: MouseEvent, node: GraphNode): void
  (e: 'contextmenu', event: MouseEvent, node: GraphNode): void
  (e: 'menu-button', event: MouseEvent, node: GraphNode): void
}>()

const { t } = useI18n()

const columns = computed<ColumnRecord[]>(() => {
  const raw = props.node.data?.columns
  return Array.isArray(raw) ? (raw as ColumnRecord[]) : []
})

const partitionCount = computed<number>(() => {
  const raw = props.node.data?.partition_count
  return typeof raw === 'number' ? raw : 0
})

const effectiveDensity = computed<ErCardDensity>(() => props.erDensity ?? 'standard')

const pkColumns = computed<ColumnRecord[]>(() => columns.value.filter((c) => c.is_pk))

const fkColSet = computed<Set<string>>(
  () => new Set((props.fkColumns ?? []).map((c) => c.trim().toLowerCase()))
)

function isFkColumn(colName: string): boolean {
  return fkColSet.value.has(colName.trim().toLowerCase())
}

const rowEstimateCompact = computed<string>(() => {
  const raw = props.node.data?.row_estimate
  if (typeof raw !== 'number' || raw <= 0) return ''
  if (raw >= 1_000_000) return `${(raw / 1_000_000).toFixed(1)}M`
  if (raw >= 1_000) return `${(raw / 1_000).toFixed(1)}k`
  return String(raw)
})

const cardSizeClass = computed(() => {
  if (props.level === 3 && effectiveDensity.value === 'compact') {
    return 'min-w-[190px] max-w-[228px] p-2.5'
  }
  if (props.level === 3 && effectiveDensity.value === 'full') {
    return 'min-w-[235px] max-w-[280px] p-3'
  }
  return 'min-w-[205px] max-w-[260px] p-3'
})

const databases = computed(() => extractServerDatabases(props.node))

const splitLabel = computed<{ schema: string; name: string }>(() => {
  const schema = typeof props.node.data?.schema_name === 'string' ? props.node.data.schema_name : ''
  const rawName = typeof props.node.data?.name === 'string' ? props.node.data.name : ''
  if (schema && rawName) {
    return { schema, name: rawName }
  }
  const dotIdx = props.node.label.indexOf('.')
  if (dotIdx > 0 && dotIdx < props.node.label.length - 1) {
    return {
      schema: props.node.label.slice(0, dotIdx),
      name: props.node.label.slice(dotIdx + 1),
    }
  }
  return { schema: '', name: props.node.label }
})
</script>

<template>
  <div
    :data-testid="`map-node-${node.id}`"
    class="cursor-pointer select-none rounded-xl border shadow-sm transition"
    :class="[
      cardSizeClass,
      node.type === 'unmapped'
        ? 'border-dashed border-amber-500 bg-amber-50 hover:bg-amber-100'
        : node.type === 'session_bridge'
          ? 'border-sky-400 bg-sky-50 hover:bg-sky-100'
          : selected
            ? 'border-tejon-emerald bg-emerald-50/40 ring-2 ring-tejon-emerald/30'
            : 'border-slate-300 bg-white hover:border-tejon-navy',
    ]"
    @click.stop="emit('select', node)"
    @dblclick.stop="emit('dblclick', $event, node)"
    @contextmenu.prevent.stop="emit('contextmenu', $event, node)"
  >
    <Handle type="target" :position="direction === 'TB' ? Position.Top : Position.Left" />
    <Handle type="source" :position="direction === 'TB' ? Position.Bottom : Position.Right" />

    <div class="flex items-center justify-between gap-1.5 text-[10px] font-semibold uppercase tracking-wide">
      <div class="flex min-w-0 items-center gap-1">
        <span
          class="rounded px-1.5 py-0.5"
          :class="
            node.type === 'unmapped'
              ? 'bg-amber-200 text-amber-900'
              : 'bg-slate-100 text-slate-700'
          "
        >
          {{ node.type }}
        </span>
        <span
          v-if="level === 3"
          class="rounded px-1.5 py-0.5"
          :class="
            node.data?.selected
              ? 'bg-emerald-100 text-emerald-800'
              : 'bg-slate-100 text-slate-500'
          "
        >
          {{ node.data?.selected ? t('map.badgeFocused') : t('map.badgeNeighbor') }}
        </span>
      </div>

      <div class="flex shrink-0 items-center gap-1">
        <span v-if="node.engine" class="text-slate-500">{{ node.engine }}</span>
        <button
          type="button"
          :data-testid="`node-menu-btn-${node.id}`"
          aria-haspopup="menu"
          :aria-expanded="menuOpen"
          :aria-label="t('map.nodeActionsAria', { label: node.label })"
          class="inline-flex h-6 w-6 items-center justify-center rounded text-slate-400 transition hover:bg-slate-100 hover:text-tejon-navy focus:outline-none focus:ring-2 focus:ring-tejon-emerald"
          @click.stop="emit('menu-button', $event, node)"
          @dblclick.stop
        >
          <MoreVertical class="h-3.5 w-3.5" />
        </button>
      </div>
    </div>

    <p
      v-if="level === 3 && splitLabel.schema"
      class="mt-1 truncate text-xs"
      :title="node.label"
    >
      <span class="font-medium text-slate-400">{{ splitLabel.schema }}.</span><span class="font-bold text-tejon-navy">{{ splitLabel.name }}</span>
    </p>
    <p v-else class="mt-1 truncate text-xs font-bold text-tejon-navy" :title="node.label">
      {{ node.label }}
    </p>

    <template v-if="node.type === 'server'">
      <p class="mt-1 truncate text-[11px] text-slate-500">
        {{
          t('map.serverSummary', {
            count: String(node.data?.database_count ?? 0),
            version: String(node.data?.engine_version || t('map.noVersion')),
          })
        }}
      </p>
      <button
        v-if="databases.length > 0"
        type="button"
        :data-testid="`server-browse-dbs-${node.id}`"
        class="mt-1.5 inline-flex items-center gap-1 rounded border border-slate-200 bg-slate-50 px-2 py-0.5 text-[10px] font-semibold text-tejon-emerald-dark hover:border-tejon-emerald hover:bg-emerald-50"
        @click.stop="emit('menu-button', $event, node)"
        @dblclick.stop
      >
        {{ t('map.serverBrowseDbs', { count: databases.length }) }} ▾
      </button>
    </template>

    <p
      v-else-if="node.type === 'unmapped'"
      class="mt-1 text-[11px] font-medium text-amber-800"
    >
      {{ t('map.unmappedHint') }}
    </p>

    <div v-if="level === 3" class="mt-2 space-y-1 border-t border-slate-200 pt-1.5">
      <p
        v-if="partitionCount > 0"
        class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
      >
        {{ t('map.collapsedPartitions', { count: partitionCount }) }}
      </p>

      <template v-if="effectiveDensity === 'compact'">
        <div class="flex flex-wrap items-center gap-1 text-[10px]">
          <span
            v-for="pk in pkColumns.slice(0, 2)"
            :key="pk.id || pk.name"
            class="max-w-[110px] truncate rounded bg-amber-50 px-1.5 py-0.5 font-mono font-semibold text-amber-800"
            :title="`PK ${pk.name}`"
          >
            PK {{ pk.name }}
          </span>
          <span
            v-if="pkColumns.length > 2"
            class="rounded bg-amber-50 px-1 py-0.5 font-mono text-amber-700"
          >
            +{{ pkColumns.length - 2 }}
          </span>
          <span class="rounded bg-slate-100 px-1.5 py-0.5 font-medium text-slate-600">
            {{ t('map.erColumnCount', { count: columns.length }) }}
          </span>
          <span
            v-if="rowEstimateCompact"
            class="rounded bg-slate-100 px-1.5 py-0.5 font-medium text-slate-500"
          >
            {{ t('map.erRowsCompact', { count: rowEstimateCompact }) }}
          </span>
        </div>
      </template>

      <template v-else-if="effectiveDensity === 'full'">
        <div
          class="nowheel nodrag max-h-56 space-y-1 overflow-y-auto pr-1"
          @wheel.stop
        >
          <div
            v-for="col in columns"
            :key="col.id || col.name"
            class="flex items-center justify-between gap-2 text-[10px] text-slate-600"
          >
            <span class="truncate font-mono">
              <strong v-if="col.is_pk" class="text-amber-700">PK </strong>
              <strong v-if="isFkColumn(col.name)" class="text-indigo-700">FK </strong>
              {{ col.name }}<span v-if="col.is_nullable" class="text-slate-400">?</span>
            </span>
            <span class="shrink-0 text-slate-400">{{ col.data_type }}</span>
          </div>
        </div>
      </template>

      <template v-else>
        <div
          v-for="col in columns.slice(0, 6)"
          :key="col.id || col.name"
          class="flex items-center justify-between gap-2 text-[10px] text-slate-600"
        >
          <span class="truncate font-mono">
            <strong v-if="col.is_pk" class="text-amber-700">PK </strong>
            <strong v-if="isFkColumn(col.name)" class="text-indigo-700">FK </strong>
            {{ col.name }}
          </span>
          <span class="shrink-0 text-slate-400">{{ col.data_type }}</span>
        </div>
        <p
          v-if="columns.length > 6"
          class="pt-0.5 text-[10px] font-medium text-slate-400"
        >
          {{ t('map.moreColumns', { count: columns.length - 6 }) }}
        </p>
      </template>
    </div>
  </div>
</template>
