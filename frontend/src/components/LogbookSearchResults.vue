<script setup lang="ts">
import { FolderTree, GitFork, Info, Search } from 'lucide-vue-next'
import { computed } from 'vue'
import { useI18n } from '../i18n'
import type {
  LogbookEntityKind,
  LogbookMatchField,
  LogbookSearchHit,
  LogbookSearchResult,
} from '../types/api'
import { dbStatusBadgeClass, isDatabaseStatus, type DatabaseStatus } from '../utils/dbStatus'
import { MARKER_TYPES, markerBadgeClass, type MarkerType } from '../utils/markers'

const KIND_ORDER: readonly LogbookEntityKind[] = [
  'database',
  'object',
  'column',
  'routine',
  'saved_query',
  'server',
]

const VALID_FIELDS = new Set<string>([
  'name',
  'human_note',
  'ai_draft',
  'native_desc',
  'dependency',
  'marker',
  'column_meta',
  'definition',
])

const props = withDefaults(
  defineProps<{
    result: LogbookSearchResult | null
    loading?: boolean
    activeKind?: string
    selectedKey?: string
    limit?: number
    offset?: number
  }>(),
  {
    loading: false,
    activeKind: '',
    selectedKey: '',
    limit: 50,
    offset: 0,
  }
)

const emit = defineEmits<{
  (e: 'select-hit', hit: LogbookSearchHit): void
  (e: 'open-in-tree', hit: LogbookSearchHit): void
  (e: 'select-kind-facet', kind: string): void
  (e: 'page-change', nextOffset: number): void
}>()

const { t } = useI18n()

const totalFacetCount = computed(() => {
  const byKind = props.result?.facets?.by_kind ?? {}
  return Object.values(byKind).reduce((sum, n) => sum + n, 0)
})

const kindFacets = computed(() => {
  const byKind = props.result?.facets?.by_kind ?? {}
  const keys = new Set<string>()
  for (const k of KIND_ORDER) {
    if ((byKind[k] ?? 0) > 0 || props.activeKind === k) {
      keys.add(k)
    }
  }
  for (const k of Object.keys(byKind)) {
    if ((byKind[k] ?? 0) > 0) keys.add(k)
  }
  return Array.from(keys).map((k) => {
    const valid = KIND_ORDER.includes(k as LogbookEntityKind)
    return {
      kind: k,
      count: byKind[k] ?? 0,
      label: valid ? t(`logbook.kindFilter_${k as LogbookEntityKind}`) : k,
    }
  })
})

const pageStart = computed(() => {
  const res = props.result
  if (!res || res.total === 0 || res.items.length === 0) return 0
  return props.offset + 1
})

const pageEnd = computed(() => {
  const res = props.result
  if (!res || res.total === 0 || res.items.length === 0) return 0
  return Math.min(res.total, props.offset + res.items.length)
})

const showPagination = computed(() => {
  const res = props.result
  if (!res) return false
  return res.total > props.limit || props.offset > 0
})

function hitCompoundKey(hit: LogbookSearchHit): string {
  return `${hit.kind.toLowerCase()}|${hit.canonical_key}`
}

function kindLabel(kind: string): string {
  const clean = kind.trim().toLowerCase()
  if (KIND_ORDER.includes(clean as LogbookEntityKind)) {
    return t(`logbook.nodeKind_${clean as LogbookEntityKind}`)
  }
  return kind
}

function markerText(marker: string): string {
  const clean = marker.trim().toLowerCase()
  if (MARKER_TYPES.includes(clean as MarkerType)) {
    return t(`bookmarks.marker_${clean as MarkerType}`)
  }
  return marker
}

function fieldLabel(field: string): string {
  const clean = field.trim().toLowerCase()
  if (VALID_FIELDS.has(clean)) {
    return t(`logbook.field_${clean as LogbookMatchField}`)
  }
  return field
}

function hitStatusBadge(hit: LogbookSearchHit): { label: string; cls: string } {
  if (hit.doc_status === 'documented') {
    if (!hit.has_human_note && hit.has_ai_draft) {
      return {
        label: t('logbook.resultsStatusAiDraft'),
        cls: 'border-amber-200 bg-amber-50 text-amber-900',
      }
    }
    return {
      label: t('logbook.resultsStatusDocumented'),
      cls: 'border-emerald-200 bg-emerald-50 text-tejon-emerald-dark',
    }
  }
  return {
    label: t('logbook.resultsStatusUndocumented'),
    cls: 'border-slate-200 bg-slate-100 text-slate-600',
  }
}
function dbStatusLabel(status?: string): string {
  const clean = (status ?? '').trim().toLowerCase()
  if (isDatabaseStatus(clean)) {
    return t(`logbook.dbStatus_${clean as DatabaseStatus}`)
  }
  return ''
}
</script>

<template>
  <div class="flex flex-col gap-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm lg:h-full lg:min-h-0">
    <p v-if="loading && !result" class="py-6 text-center text-slate-500">
      {{ t('logbook.resultsSearching') }}
    </p>

    <template v-else-if="result">
      <div class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-b border-slate-100 pb-2.5">
        <div class="flex items-center gap-2">
          <Search class="h-4 w-4 text-tejon-emerald-dark" aria-hidden="true" />
          <span data-testid="logbook-results-count" class="font-bold text-tejon-navy">
            {{ t('logbook.resultsCountBanner', { total: result.total, ms: result.took_ms }) }}
          </span>
          <span v-if="loading" class="text-[11px] text-slate-500">
            {{ t('logbook.resultsSearching') }}
          </span>
        </div>

        <div
          v-if="kindFacets.length > 0"
          data-testid="logbook-results-facets"
          class="flex flex-wrap items-center gap-1.5"
        >
          <button
            type="button"
            data-testid="search-facet-all"
            class="rounded-full border px-2.5 py-0.5 text-[11px] font-semibold transition"
            :class="
              !activeKind
                ? 'border-tejon-navy bg-tejon-navy text-white'
                : 'border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100'
            "
            @click="emit('select-kind-facet', '')"
          >
            {{ t('logbook.resultsFacetAll', { count: totalFacetCount }) }}
          </button>
          <button
            v-for="facet in kindFacets"
            :key="facet.kind"
            type="button"
            :data-testid="`search-facet-${facet.kind}`"
            class="rounded-full border px-2.5 py-0.5 text-[11px] font-semibold transition"
            :class="
              activeKind === facet.kind
                ? 'border-tejon-navy bg-tejon-navy text-white'
                : 'border-slate-200 bg-slate-50 text-slate-700 hover:bg-slate-100'
            "
            @click="emit('select-kind-facet', facet.kind)"
          >
            {{ facet.label }} ({{ facet.count }})
          </button>
        </div>
      </div>

      <div
        v-if="result.relaxed_match"
        data-testid="logbook-results-relaxed-banner"
        role="status"
        class="flex shrink-0 items-center gap-2 rounded-lg border border-sky-200 bg-sky-50 px-3 py-2 text-[11px] font-medium text-sky-900"
      >
        <Info class="h-3.5 w-3.5 shrink-0 text-sky-700" aria-hidden="true" />
        <span>{{ t('logbook.resultsRelaxedBanner') }}</span>
      </div>

      <div
        v-if="!loading && result.items.length === 0"
        data-testid="logbook-results-empty"
        class="space-y-1 rounded-lg border border-dashed border-slate-200 bg-slate-50 p-6 text-center"
      >
        <p class="font-bold text-tejon-navy">{{ t('logbook.resultsEmptyTitle') }}</p>
        <p class="text-[11px] text-slate-500">{{ t('logbook.resultsEmptyHint') }}</p>
      </div>

      <div
        v-else
        data-testid="logbook-results-scroll"
        class="max-h-[65vh] space-y-2.5 overflow-y-auto pr-1 lg:min-h-0 lg:max-h-none lg:flex-1"
      >
        <article
          v-for="(hit, idx) in result.items"
          :key="`${hit.kind}|${hit.canonical_key}|${idx}`"
          :data-testid="`search-hit-card-${idx}`"
          class="cursor-pointer space-y-1.5 rounded-lg border p-3 transition"
          :class="
            selectedKey && selectedKey.toLowerCase() === hitCompoundKey(hit).toLowerCase()
              ? 'border-tejon-navy bg-slate-50 ring-1 ring-tejon-navy'
              : 'border-slate-200 bg-white hover:border-tejon-emerald hover:bg-emerald-50/20'
          "
          @click="emit('select-hit', hit)"
        >
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0 flex-1 space-y-0.5">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-bold uppercase text-slate-700">
                  {{ kindLabel(hit.kind) }}
                </span>
                <button
                  type="button"
                  class="truncate text-left font-mono text-xs font-bold text-tejon-navy hover:underline"
                  @click.stop="emit('select-hit', hit)"
                >
                  {{ hit.title }}
                </button>
                <span
                  v-if="hit.data_type"
                  class="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-700"
                >
                  {{ hit.data_type }}
                </span>
                <span
                  class="rounded border px-1.5 py-0.5 text-[10px] font-semibold"
                  :class="hitStatusBadge(hit).cls"
                >
                  {{ hitStatusBadge(hit).label }}
                </span>
                <span
                  v-if="hit.marker"
                  class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                  :class="markerBadgeClass((hit.marker as MarkerType) || 'review')"
                >
                  {{ markerText(hit.marker) }}
                </span>
                <span
                  v-if="hit.kind === 'database' && isDatabaseStatus(hit.db_status)"
                  :data-testid="`search-hit-db-status-${idx}`"
                  class="rounded border px-1.5 py-0.5 text-[10px] font-bold"
                  :class="dbStatusBadgeClass(hit.db_status as DatabaseStatus)"
                >
                  {{ dbStatusLabel(hit.db_status) }}
                </span>
              </div>
              <p class="truncate text-[11px] text-slate-500">{{ hit.breadcrumb }}</p>
            </div>

            <div class="flex shrink-0 items-center gap-1.5">
              <span
                v-if="hit.outgoing_dep_count > 0"
                class="inline-flex items-center gap-0.5 rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
              >
                <GitFork class="h-2.5 w-2.5" aria-hidden="true" />
                {{ t('logbook.resultsOutgoingDepsBadge', { count: hit.outgoing_dep_count }) }}
              </span>
              <span
                v-if="hit.incoming_dep_count > 0"
                class="inline-flex items-center gap-0.5 rounded bg-purple-50 px-1.5 py-0.5 text-[10px] font-semibold text-purple-800"
              >
                {{ t('logbook.resultsIncomingDepsBadge', { count: hit.incoming_dep_count }) }}
              </span>
              <button
                v-if="hit.kind !== 'saved_query'"
                type="button"
                :data-testid="`search-hit-open-tree-btn-${idx}`"
                class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
                @click.stop="emit('open-in-tree', hit)"
              >
                <FolderTree class="h-3 w-3 text-tejon-emerald-dark" aria-hidden="true" />
                {{ t('logbook.resultsOpenInTreeBtn') }}
              </button>
            </div>
          </div>

          <div v-if="hit.snippet_field" class="flex items-center gap-1.5 text-[10px] font-semibold text-slate-500">
            <span class="rounded bg-amber-50 px-1.5 py-0.5 text-amber-900">
              {{ t('logbook.resultsMatchedInLabel', { field: fieldLabel(hit.snippet_field) }) }}
            </span>
          </div>

          <p
            v-if="hit.snippet_segments && hit.snippet_segments.length > 0"
            data-testid="search-hit-snippet"
            class="text-[11px] leading-relaxed text-slate-700"
          >
            <template v-for="(seg, sIdx) in hit.snippet_segments" :key="sIdx">
              <mark
                v-if="seg.match"
                class="rounded bg-amber-200/80 px-0.5 font-semibold text-slate-950"
              >{{ seg.text }}</mark>
              <span v-else>{{ seg.text }}</span>
            </template>
          </p>
          <p v-else-if="hit.human_note_preview" class="text-[11px] leading-relaxed text-slate-700">
            {{ hit.human_note_preview }}
          </p>
          <p v-else-if="hit.native_description" class="text-[11px] leading-relaxed text-slate-600">
            <span class="font-semibold">{{ t('logbook.nativeDescLabel') }}:</span>
            {{ hit.native_description }}
          </p>
        </article>
      </div>

      <div
        v-if="showPagination"
        data-testid="logbook-results-pagination"
        class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-2.5 text-[11px] text-slate-600"
      >
        <span>
          {{ t('logbook.resultsPageSummary', { start: pageStart, end: pageEnd, total: result.total }) }}
        </span>
        <div class="flex items-center gap-2">
          <button
            type="button"
            data-testid="search-prev-page-btn"
            :disabled="offset <= 0 || loading"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-45"
            @click="emit('page-change', Math.max(0, offset - limit))"
          >
            {{ t('logbook.resultsPrevPageBtn') }}
          </button>
          <button
            type="button"
            data-testid="search-next-page-btn"
            :disabled="!result.has_more || loading"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1 font-semibold text-slate-700 hover:bg-slate-50 disabled:cursor-not-allowed disabled:opacity-45"
            @click="emit('page-change', offset + limit)"
          >
            {{ t('logbook.resultsNextPageBtn') }}
          </button>
        </div>
      </div>
    </template>
  </div>
</template>
