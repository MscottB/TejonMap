<script setup lang="ts">
import { computed, ref } from 'vue'
import { ArrowLeftRight, ArrowUpDown, Columns3, Download, Maximize2, Network, Search, Table2, X, ZoomIn, ZoomOut } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { GraphNode } from '../types/api'
import type { ErCardDensity, ErLayoutMode, ErViewMode } from '../utils/erViews'
import type { LayoutDirection } from '../utils/graphLayout'

const props = defineProps<{
  nodes: GraphNode[]
  direction: LayoutDirection
  hasFocus: boolean
  level?: 1 | 2 | 3
  erViewMode?: ErViewMode
  erLayoutMode?: ErLayoutMode
  erCardDensity?: ErCardDensity
}>()

const emit = defineEmits<{
  (e: 'toggle-direction'): void
  (e: 'zoom-in'): void
  (e: 'zoom-out'): void
  (e: 'fit-view'): void
  (e: 'clear-focus'): void
  (e: 'focus-node', node: GraphNode): void
  (e: 'update:erViewMode', val: ErViewMode): void
  (e: 'update:erLayoutMode', val: ErLayoutMode): void
  (e: 'update:erCardDensity', val: ErCardDensity): void
  (e: 'export-image', format: 'png' | 'svg'): void
}>()

const { t } = useI18n()
const searchText = ref('')

const isLevel3 = computed(() => props.level === 3)
const activeErView = computed<ErViewMode>(() => props.erViewMode ?? 'diagram')
const activeErLayout = computed<ErLayoutMode>(() => props.erLayoutMode ?? 'hierarchy')
const activeErDensity = computed<ErCardDensity>(() => props.erCardDensity ?? 'standard')
const isDiagramActive = computed(() => !isLevel3.value || activeErView.value === 'diagram')
const showDirectionToggle = computed(
  () => !isLevel3.value || (activeErView.value === 'diagram' && activeErLayout.value === 'hierarchy')
)

const matchingNodes = computed(() => {
  const needle = searchText.value.trim().toLowerCase()
  if (!needle) return []
  return props.nodes
    .filter((n) => n.label.toLowerCase().includes(needle) || n.type.toLowerCase().includes(needle))
    .slice(0, 8)
})

function pickNode(node: GraphNode): void {
  searchText.value = ''
  emit('focus-node', node)
}
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 bg-slate-50/90 px-3 py-2 text-xs">
    <div class="relative flex flex-wrap items-center gap-1.5">
      <div class="relative">
        <Search class="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400" />
        <input
          v-model="searchText"
          type="text"
          data-testid="map-node-search"
          :placeholder="t('map.searchNodePlaceholder')"
          class="w-48 rounded-md border border-slate-300 bg-white py-1 pl-7 pr-2 text-[11px] focus:border-tejon-emerald focus:outline-none sm:w-56"
        />
        <div
          v-if="searchText.trim().length > 0"
          class="absolute left-0 top-full z-30 mt-1 max-h-56 w-64 overflow-y-auto rounded-lg border border-slate-200 bg-white p-1 shadow-lg"
        >
          <p v-if="matchingNodes.length === 0" class="px-2 py-1.5 text-[11px] text-slate-400">
            {{ t('map.searchNoMatches') }}
          </p>
          <button
            v-for="item in matchingNodes"
            :key="item.id"
            type="button"
            class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left text-[11px] hover:bg-emerald-50"
            @click="pickNode(item)"
          >
            <span class="truncate font-medium text-tejon-navy">{{ item.label }}</span>
            <span class="shrink-0 rounded bg-slate-100 px-1 text-[10px] uppercase text-slate-500">
              {{ item.type }}
            </span>
          </button>
        </div>
      </div>

      <div
        v-if="isLevel3"
        class="inline-flex overflow-hidden rounded-md border border-slate-300 bg-white text-[11px]"
      >
        <button
          type="button"
          data-testid="er-view-mode-diagram"
          class="inline-flex items-center gap-1 px-2 py-1 font-medium transition"
          :class="activeErView === 'diagram' ? 'bg-tejon-navy text-white' : 'text-slate-700 hover:bg-slate-100'"
          @click="emit('update:erViewMode', 'diagram')"
        >
          <Network class="h-3 w-3" />
          {{ t('map.erViewDiagram') }}
        </button>
        <button
          type="button"
          data-testid="er-view-mode-relations"
          class="inline-flex items-center gap-1 border-x border-slate-200 px-2 py-1 font-medium transition"
          :class="activeErView === 'relations' ? 'bg-tejon-navy text-white' : 'text-slate-700 hover:bg-slate-100'"
          @click="emit('update:erViewMode', 'relations')"
        >
          <Table2 class="h-3 w-3" />
          {{ t('map.erViewRelations') }}
        </button>
        <button
          type="button"
          data-testid="er-view-mode-impact"
          class="inline-flex items-center gap-1 px-2 py-1 font-medium transition"
          :class="activeErView === 'impact' ? 'bg-tejon-navy text-white' : 'text-slate-700 hover:bg-slate-100'"
          @click="emit('update:erViewMode', 'impact')"
        >
          <Columns3 class="h-3 w-3" />
          {{ t('map.erViewImpact') }}
        </button>
      </div>

      <template v-if="isLevel3 && activeErView === 'diagram'">
        <select
          :value="activeErLayout"
          data-testid="er-layout-mode-select"
          :aria-label="t('map.erLayoutLabel')"
          class="rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="emit('update:erLayoutMode', ($event.target as HTMLSelectElement).value as ErLayoutMode)"
        >
          <option value="hierarchy">{{ t('map.erLayoutHierarchy') }}</option>
          <option value="radial">{{ t('map.erLayoutRadial') }}</option>
          <option value="schema">{{ t('map.erLayoutSchema') }}</option>
        </select>

        <select
          :value="activeErDensity"
          data-testid="er-density-select"
          :aria-label="t('map.erDensityLabel')"
          class="rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 focus:border-tejon-emerald focus:outline-none"
          @change="emit('update:erCardDensity', ($event.target as HTMLSelectElement).value as ErCardDensity)"
        >
          <option value="compact">{{ t('map.erDensityCompact') }}</option>
          <option value="standard">{{ t('map.erDensityStandard') }}</option>
          <option value="full">{{ t('map.erDensityFull') }}</option>
        </select>
      </template>

      <button
        v-if="showDirectionToggle"
        type="button"
        data-testid="map-direction-toggle"
        class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
        @click="emit('toggle-direction')"
      >
        <ArrowLeftRight v-if="direction === 'LR'" class="h-3.5 w-3.5 text-tejon-emerald-dark" />
        <ArrowUpDown v-else class="h-3.5 w-3.5 text-tejon-emerald-dark" />
        {{ direction === 'LR' ? t('map.directionLR') : t('map.directionTB') }}
      </button>

      <div
        v-if="isDiagramActive"
        class="inline-flex items-center rounded-md border border-slate-300 bg-white"
      >
        <button
          type="button"
          :title="t('map.zoomIn')"
          class="px-1.5 py-1 text-slate-600 hover:bg-slate-100"
          @click="emit('zoom-in')"
        >
          <ZoomIn class="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          :title="t('map.zoomOut')"
          class="border-x border-slate-200 px-1.5 py-1 text-slate-600 hover:bg-slate-100"
          @click="emit('zoom-out')"
        >
          <ZoomOut class="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          data-testid="map-fit-view-btn"
          :title="t('map.fitView')"
          class="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
          @click="emit('fit-view')"
        >
          <Maximize2 class="h-3 w-3" />
          {{ t('map.fitView') }}
        </button>
      </div>

      <div
        v-if="isDiagramActive && nodes.length > 0"
        class="inline-flex items-center overflow-hidden rounded-md border border-slate-300 bg-white"
      >
        <button
          type="button"
          data-testid="map-export-png-btn"
          :title="t('map.exportPngTitle')"
          class="inline-flex items-center gap-1 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
          @click="emit('export-image', 'png')"
        >
          <Download class="h-3 w-3 text-tejon-emerald-dark" />
          {{ t('map.exportPngBtn') }}
        </button>
        <button
          type="button"
          data-testid="map-export-svg-btn"
          :title="t('map.exportSvgTitle')"
          class="border-l border-slate-200 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-100"
          @click="emit('export-image', 'svg')"
        >
          {{ t('map.exportSvgBtn') }}
        </button>
      </div>

      <button
        v-if="hasFocus"
        type="button"
        data-testid="map-clear-focus-btn"
        class="inline-flex items-center gap-1 rounded-md border border-emerald-300 bg-emerald-50 px-2 py-1 text-[11px] font-semibold text-emerald-900 hover:bg-emerald-100"
        @click="emit('clear-focus')"
      >
        <X class="h-3 w-3" />
        {{ t('map.clearFocus') }}
      </button>
    </div>

    <div
      v-if="isDiagramActive"
      class="hidden items-center gap-2 text-[10px] font-semibold text-slate-600 xl:flex"
    >
      <span class="text-slate-400">{{ t('map.legendTitle') }}</span>
      <span class="inline-flex items-center gap-1"><i class="h-2 w-2 rounded-full bg-slate-500" />catalog</span>
      <span class="inline-flex items-center gap-1"><i class="h-2 w-2 rounded-full bg-emerald-600" />code</span>
      <span class="inline-flex items-center gap-1"><i class="h-2 w-2 rounded-full bg-sky-600" />session</span>
      <span class="inline-flex items-center gap-1"><i class="h-2 w-2 rounded-full bg-amber-600" />manual</span>
    </div>
  </div>
</template>
