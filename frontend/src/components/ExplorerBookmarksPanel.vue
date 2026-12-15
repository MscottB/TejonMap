<script setup lang="ts">
import { Code2, Database, Play, Server, Star, Table2 } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import CatalogMarkerFilter from './CatalogMarkerFilter.vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import {
  dbStatusBadgeClass,
  extractDatabaseStatus,
  type DatabaseStatus,
} from '../utils/dbStatus'
import {
  countMarkerFilters,
  extractMarkerType,
  markerBadgeClass,
  matchesMarkerFilter,
  stripSystemBookmarkTags,
  type MarkerFilter,
  type MarkerType,
} from '../utils/markers'
import type { CatalogBookmarkRecord } from '../types/api'

const props = defineProps<{
  bookmarks: CatalogBookmarkRecord[]
}>()

const emit = defineEmits<{
  (e: 'select', rec: CatalogBookmarkRecord): void
  (e: 'create-query', rec: CatalogBookmarkRecord): void
}>()

const { t } = useI18n()
const PAGE_SIZE = 50
const filterText = ref('')
const markerFilter = ref<MarkerFilter>('')
const limit = ref(PAGE_SIZE)

// "any" is zeroed: every row here is already a bookmark, so that chip would filter nothing.
const markerCounts = computed(() => ({ ...countMarkerFilters(props.bookmarks), any: 0 }))

function markerLabel(tier: MarkerType): string {
  switch (tier) {
    case 'critical':
      return t('bookmarks.marker_critical')
    case 'important':
      return t('bookmarks.marker_important')
    case 'review':
      return t('bookmarks.marker_review')
    case 'deprecated':
      return t('bookmarks.marker_deprecated')
  }
}

const filtered = computed(() => {
  const needle = filterText.value.trim().toLowerCase()
  return props.bookmarks.filter((item) => {
    if (!matchesMarkerFilter(item, markerFilter.value)) return false
    if (!needle) return true
    return (
      item.label.toLowerCase().includes(needle) ||
      item.group_name.toLowerCase().includes(needle) ||
      item.recommended_account.toLowerCase().includes(needle) ||
      item.tags.some((tag) => tag.toLowerCase().includes(needle))
    )
  })
})

watch([filterText, markerFilter], () => {
  limit.value = PAGE_SIZE
})
</script>

<template>
  <div data-testid="explorer-bookmarks-panel" class="space-y-2.5 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <h3 class="text-sm font-bold text-tejon-navy">
      {{ t('bookmarks.panelTitle', { count: bookmarks.length }) }}
    </h3>

    <CatalogMarkerFilter v-model="markerFilter" :counts="markerCounts" test-id-prefix="bookmarks" />

    <input
      v-if="bookmarks.length > 0"
      v-model="filterText"
      type="text"
      data-testid="bookmarks-filter-input"
      :placeholder="t('bookmarks.filterPlaceholder')"
      :aria-label="t('bookmarks.filterPlaceholder')"
      class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
    />

    <p v-if="filtered.length === 0" class="text-xs text-slate-500">
      {{ bookmarks.length === 0 ? t('bookmarks.emptyPanel') : t('explorer.bookmarksNoFilterHits') }}
    </p>

    <div v-else class="max-h-60 space-y-1.5 overflow-y-auto pr-0.5 text-xs">
      <div
        v-for="item in filtered.slice(0, limit)"
        :key="item.id || `${item.target_kind}:${item.target_id}`"
        class="flex items-start justify-between gap-2 rounded-lg border border-slate-200 p-2 hover:border-tejon-emerald hover:bg-emerald-50/30"
      >
        <button
          type="button"
          :data-testid="`bookmark-hit-${item.target_id}`"
          class="min-w-0 flex-1 text-left"
          @click="emit('select', item)"
        >
          <div class="flex items-center gap-1.5">
            <Server v-if="item.target_kind === 'server'" class="h-3.5 w-3.5 shrink-0 text-slate-600" />
            <Database v-else-if="item.target_kind === 'database'" class="h-3.5 w-3.5 shrink-0 text-sky-600" />
            <Code2 v-else-if="item.target_kind === 'routine'" class="h-3.5 w-3.5 shrink-0 text-indigo-600" />
            <Table2 v-else class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
            <span class="truncate font-semibold text-tejon-navy" :title="item.label || item.target_id">
              {{ item.label || item.target_id }}
            </span>
            <Star v-if="item.is_favorite" class="h-3 w-3 shrink-0 fill-amber-400 text-amber-500" />
          </div>
          <div class="mt-1 flex flex-wrap gap-1">
            <span
              v-if="extractMarkerType(item.tags)"
              data-testid="bookmark-marker-badge"
              class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
              :class="markerBadgeClass(extractMarkerType(item.tags) as MarkerType)"
            >
              {{ markerLabel(extractMarkerType(item.tags) as MarkerType) }}
            </span>
            <span
              v-if="extractDatabaseStatus(item.tags)"
              class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
              :class="dbStatusBadgeClass(extractDatabaseStatus(item.tags) as DatabaseStatus)"
            >
              {{ t(`logbook.dbStatus_${extractDatabaseStatus(item.tags) as DatabaseStatus}`) }}
            </span>
            <span v-if="item.group_name" class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] text-indigo-800">
              {{ item.group_name }}
            </span>
            <span
              v-for="tag in stripSystemBookmarkTags(item.tags)"
              :key="tag"
              class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600"
            >
              #{{ tag }}
            </span>
            <span v-if="item.recommended_account" class="rounded bg-emerald-50 px-1.5 py-0.5 font-mono text-[10px] text-emerald-800">
              {{ item.recommended_account }}
            </span>
          </div>
        </button>
        <button
          type="button"
          :title="t('bookmarks.createQueryBtn')"
          class="shrink-0 rounded border border-slate-200 bg-white p-1 text-slate-600 hover:border-tejon-emerald hover:text-tejon-emerald"
          @click="emit('create-query', item)"
        >
          <Play class="h-3 w-3" />
        </button>
      </div>
      <ExplorerShowMoreButton
        :shown="limit"
        :total="filtered.length"
        test-id="bookmarks-more"
        @more="limit += PAGE_SIZE"
      />
    </div>
  </div>
</template>
