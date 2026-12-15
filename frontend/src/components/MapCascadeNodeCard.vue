<script setup lang="ts">
import { Handle, Position } from '@vue-flow/core'
import { MoreVertical } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from '../i18n'
import type { CascadeNode } from '../types/api'
import { cascadeNodeDisplayName } from '../utils/cascadeGraph'
import type { LayoutDirection } from '../utils/graphLayout'

const props = defineProps<{
  node: CascadeNode
  isRoot: boolean
  direction: LayoutDirection
  selected: boolean
  sharedCount?: number
  menuOpen?: boolean
}>()

const emit = defineEmits<{
  (e: 'select', node: CascadeNode): void
  (e: 'contextmenu', event: MouseEvent, node: CascadeNode): void
  (e: 'menu-button', event: MouseEvent, node: CascadeNode): void
}>()

const { t } = useI18n()

const isTrigger = computed(() => (props.node.sub_type || '').toUpperCase() === 'TRIGGER')

const cardToneClass = computed(() => {
  if (props.selected) {
    return 'border-tejon-emerald bg-emerald-50/50 ring-2 ring-tejon-emerald/35'
  }
  if (props.isRoot) {
    return 'border-tejon-navy bg-slate-50 ring-2 ring-tejon-navy/25'
  }
  if (props.node.kind === 'external') {
    return 'border-dashed border-slate-400 bg-slate-50 hover:border-slate-500'
  }
  if (isTrigger.value) {
    return 'border-amber-400 bg-amber-50/75 hover:border-amber-500'
  }
  if (props.node.kind === 'routine') {
    return 'border-indigo-300 bg-indigo-50/60 hover:border-indigo-400'
  }
  return 'border-emerald-300 bg-white hover:border-tejon-emerald'
})

const typeBadgeClass = computed(() => {
  if (props.node.kind === 'external') return 'bg-slate-200 text-slate-700'
  if (isTrigger.value) return 'bg-amber-200 text-amber-950'
  if (props.node.kind === 'routine') return 'bg-indigo-100 text-indigo-900'
  return 'bg-emerald-100 text-emerald-900'
})

const depthLabel = computed(() => {
  if (props.isRoot || props.node.depth === 0) return t('cascade.rootBadge')
  return props.node.depth > 0 ? `+${props.node.depth}` : `${props.node.depth}`
})
</script>

<template>
  <div
    :data-testid="`cascade-node-${node.id}`"
    class="min-w-[215px] max-w-[260px] cursor-pointer select-none rounded-xl border p-2.5 shadow-sm transition"
    :class="cardToneClass"
    @click.stop="emit('select', node)"
    @contextmenu.prevent.stop="emit('contextmenu', $event, node)"
  >
    <Handle type="target" :position="direction === 'TB' ? Position.Top : Position.Left" />
    <Handle type="source" :position="direction === 'TB' ? Position.Bottom : Position.Right" />

    <div class="flex items-center justify-between gap-1.5 text-[10px] font-bold uppercase tracking-wide">
      <div class="flex min-w-0 items-center gap-1">
        <span class="rounded px-1.5 py-0.5" :class="typeBadgeClass">
          {{ node.sub_type || node.kind }}
        </span>
        <span
          v-if="(sharedCount ?? 0) >= 2"
          data-testid="cascade-node-shared-badge"
          class="rounded bg-teal-100 px-1.5 py-0.5 font-semibold normal-case text-teal-900"
        >
          {{ t('cascade.sharedBadge', { count: sharedCount ?? 0 }) }}
        </span>
      </div>
      <div class="flex shrink-0 items-center gap-1">
        <span
          class="rounded px-1.5 py-0.5 font-mono"
          :class="isRoot ? 'bg-tejon-navy text-white' : 'bg-slate-100 text-slate-600'"
        >
          {{ depthLabel }}
        </span>
        <button
          type="button"
          :data-testid="`cascade-node-menu-btn-${node.id}`"
          aria-haspopup="menu"
          :aria-expanded="Boolean(menuOpen)"
          :aria-label="t('map.nodeActionsAria', { label: cascadeNodeDisplayName(node) })"
          class="inline-flex h-5 w-5 items-center justify-center rounded text-slate-400 transition hover:bg-slate-200/70 hover:text-tejon-navy focus:outline-none focus:ring-2 focus:ring-tejon-emerald"
          @click.stop="emit('menu-button', $event, node)"
        >
          <MoreVertical class="h-3.5 w-3.5" />
        </button>
      </div>
    </div>

    <p
      class="mt-1 truncate font-mono text-xs font-bold text-tejon-navy"
      :title="cascadeNodeDisplayName(node, true)"
    >
      {{ cascadeNodeDisplayName(node) }}
    </p>

    <div
      v-if="node.trigger_event || node.cross_db || node.has_dynamic_sql || node.is_encrypted"
      class="mt-1.5 flex flex-wrap items-center gap-1 text-[10px]"
    >
      <span
        v-if="node.trigger_event"
        class="rounded border border-amber-300 bg-white/90 px-1.5 py-0.5 font-semibold text-amber-900"
      >
        {{ node.trigger_event }}
      </span>
      <span
        v-if="node.cross_db"
        class="rounded bg-sky-100 px-1.5 py-0.5 font-semibold text-sky-900"
      >
        {{ node.database_name }}
      </span>
      <span
        v-if="node.has_dynamic_sql"
        class="rounded border border-amber-300 bg-amber-100 px-1.5 py-0.5 font-semibold text-amber-900"
      >
        {{ t('lineage.dynamicSqlBadge') }}
      </span>
      <span
        v-if="node.is_encrypted"
        class="rounded bg-slate-200 px-1.5 py-0.5 font-semibold text-slate-700"
      >
        {{ t('cascade.encryptedBadge') }}
      </span>
    </div>

    <p v-if="node.activity && node.activity.run_count > 0" class="mt-1 truncate text-[10px] text-slate-600">
      {{ t('cascade.nodeRunsCompact', { count: node.activity.run_count }) }}
    </p>

    <div
      v-if="node.applications && node.applications.length > 0"
      class="mt-1.5 flex flex-wrap items-center gap-1 text-[10px]"
    >
      <span
        v-for="appRef in node.applications.slice(0, 2)"
        :key="appRef.id"
        class="max-w-[115px] truncate rounded-full border border-indigo-200 bg-indigo-50 px-1.5 py-0.5 font-semibold text-indigo-900"
        :title="appRef.name"
      >
        {{ appRef.name }}
      </span>
      <span
        v-if="node.applications.length > 2"
        class="rounded-full bg-indigo-100 px-1.5 py-0.5 font-bold text-indigo-900"
      >
        +{{ node.applications.length - 2 }}
      </span>
    </div>
  </div>
</template>
