<script setup lang="ts">
import { Code2, Compass, Table2, X } from 'lucide-vue-next'
import { computed, reactive, watch } from 'vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import type { AnnotationRecord, SearchResults } from '../types/api'

const props = defineProps<{
  results: SearchResults | null
}>()

// Short first page per category so all four stay reachable without scrolling past 100 rows.
const PAGE_SIZE = 20
// Mirrors searchResultCap in internal/app/explorer.go: a category at the cap is probably truncated.
const BACKEND_CAP = 100

const emit = defineEmits<{
  (e: 'select-object', id: string): void
  (e: 'trace-column', objectId: string, columnName: string): void
  (e: 'open-routine', id: string, ctx: { serverId: string; databaseId: string; databaseName: string }): void
  (e: 'open-annotation', ann: AnnotationRecord): void
  (e: 'clear'): void
}>()

const { t } = useI18n()

const limits = reactive({ objects: PAGE_SIZE, columns: PAGE_SIZE, routines: PAGE_SIZE, annotations: PAGE_SIZE })

watch(
  () => props.results,
  () => {
    limits.objects = limits.columns = limits.routines = limits.annotations = PAGE_SIZE
  }
)

const effectiveCap = computed(() => props.results?.search_cap || BACKEND_CAP)

const truncated = computed(() => {
  const r = props.results
  if (!r) return false
  const hasExplicitFlags =
    r.search_cap !== undefined ||
    r.objects_truncated !== undefined ||
    r.columns_truncated !== undefined ||
    r.routines_truncated !== undefined ||
    r.annotations_truncated !== undefined
  if (hasExplicitFlags) {
    return Boolean(
      r.objects_truncated || r.columns_truncated || r.routines_truncated || r.annotations_truncated
    )
  }
  return [r.objects, r.columns, r.routines, r.annotations].some((list) => list.length >= BACKEND_CAP)
})
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="flex items-center justify-between gap-2">
      <h3 class="text-sm font-bold text-tejon-navy">{{ t('explorer.resultsTitle') }}</h3>
      <button
        v-if="results"
        type="button"
        data-testid="explorer-clear-search-btn"
        class="inline-flex items-center gap-1 rounded border border-slate-200 px-2 py-0.5 text-[11px] font-semibold text-slate-600 hover:bg-slate-50"
        @click="emit('clear')"
      >
        <X class="h-3 w-3" />
        {{ t('explorer.clearSearchBtn') }}
      </button>
    </div>

    <p v-if="!results" class="mt-2 text-xs text-slate-500">
      {{ t('explorer.resultsEmptyPrompt') }}
    </p>

    <div v-else class="mt-3 space-y-4 text-xs">
      <p
        v-if="truncated"
        data-testid="search-cap-notice"
        class="rounded-lg bg-amber-50 px-3 py-2 text-[11px] text-amber-900"
      >
        {{ t('explorer.searchCapNotice', { cap: effectiveCap }) }}
      </p>

      <div v-if="results.objects.length > 0" class="space-y-1.5">
        <p class="font-semibold uppercase tracking-wide text-slate-500">
          {{ t('explorer.tablesViews', { count: results.objects.length }) }}
        </p>
        <button
          v-for="obj in results.objects.slice(0, limits.objects)"
          :key="obj.id"
          type="button"
          :data-testid="`search-hit-obj-${obj.id}`"
          class="flex w-full items-center justify-between gap-2 rounded-lg border border-slate-200 px-3 py-2 text-left hover:border-tejon-emerald hover:bg-emerald-50/40"
          @click="emit('select-object', obj.id)"
        >
          <span class="flex min-w-0 flex-1 items-center gap-2 font-medium text-tejon-navy">
            <Table2 class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
            <span class="truncate">{{ obj.schema_name ? `${obj.schema_name}.` : '' }}{{ obj.name }}</span>
          </span>
          <span class="shrink-0 text-[10px] text-slate-500">{{ obj.database_name }}</span>
        </button>
        <ExplorerShowMoreButton
          :shown="limits.objects"
          :total="results.objects.length"
          test-id="search-more-objects"
          @more="limits.objects += PAGE_SIZE"
        />
      </div>

      <div v-if="results.columns.length > 0" class="space-y-1.5">
        <p class="font-semibold uppercase tracking-wide text-slate-500">
          {{ t('explorer.columns', { count: results.columns.length }) }}
        </p>
        <div
          v-for="col in results.columns.slice(0, limits.columns)"
          :key="col.id"
          class="flex w-full items-center gap-1 rounded-lg border border-slate-200 hover:border-tejon-emerald"
        >
          <button
            type="button"
            class="flex min-w-0 flex-1 items-center justify-between gap-2 px-3 py-1.5 text-left"
            @click="emit('select-object', col.object_id)"
          >
            <span class="min-w-0 flex-1 truncate font-mono text-slate-800">
              {{ col.schema_name ? `${col.schema_name}.` : '' }}{{ col.object_name }}.<strong>{{ col.name }}</strong>
            </span>
            <span class="flex shrink-0 items-center gap-1.5">
              <span
                v-if="col.database_name"
                class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600"
              >
                {{ col.server_name ? `${col.server_name} / ${col.database_name}` : col.database_name }}
              </span>
              <span class="font-mono text-[10px] text-slate-500">{{ col.data_type }}</span>
            </span>
          </button>
          <button
            type="button"
            :data-testid="`search-trace-col-${col.id}`"
            :title="t('explorer.columnTrace.btnTooltip', { column: col.name })"
            :aria-label="t('explorer.columnTrace.btnTooltip', { column: col.name })"
            class="mr-1.5 shrink-0 rounded-md p-1 text-tejon-emerald-dark hover:bg-emerald-50"
            @click="emit('trace-column', col.object_id, col.name)"
          >
            <Compass class="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
        <ExplorerShowMoreButton
          :shown="limits.columns"
          :total="results.columns.length"
          test-id="search-more-columns"
          @more="limits.columns += PAGE_SIZE"
        />
      </div>

      <div v-if="results.routines.length > 0" class="space-y-1.5">
        <p class="font-semibold uppercase tracking-wide text-slate-500">
          {{ t('explorer.sqlRoutines', { count: results.routines.length }) }}
        </p>
        <button
          v-for="rt in results.routines.slice(0, limits.routines)"
          :key="rt.id"
          type="button"
          class="w-full rounded-lg border border-slate-200 px-3 py-2 text-left hover:border-tejon-emerald"
          @click="emit('open-routine', rt.id, { serverId: rt.server_id, databaseId: rt.database_id, databaseName: rt.database_name })"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="flex min-w-0 flex-1 items-center gap-1.5 font-semibold text-tejon-navy">
              <Code2 class="h-3.5 w-3.5 shrink-0 text-indigo-600" />
              <span class="truncate">{{ rt.schema_name ? `${rt.schema_name}.` : '' }}{{ rt.name }}</span>
            </span>
            <span class="flex shrink-0 items-center gap-1">
              <span
                v-if="rt.database_name"
                class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600"
              >
                {{ rt.database_name }}
              </span>
              <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px]">{{ rt.routine_type }}</span>
            </span>
          </div>
          <p v-if="rt.match_snippet" class="mt-1 truncate font-mono text-[10px] text-slate-500">
            {{ rt.match_snippet }}
          </p>
        </button>
        <ExplorerShowMoreButton
          :shown="limits.routines"
          :total="results.routines.length"
          test-id="search-more-routines"
          @more="limits.routines += PAGE_SIZE"
        />
      </div>

      <div v-if="results.annotations.length > 0" class="space-y-1.5">
        <p class="font-semibold uppercase tracking-wide text-slate-500">
          {{ t('explorer.notesAnnotations', { count: results.annotations.length }) }}
        </p>
        <button
          v-for="ann in results.annotations.slice(0, limits.annotations)"
          :key="ann.id"
          type="button"
          :data-testid="`search-hit-ann-${ann.id}`"
          class="w-full rounded-lg border border-slate-200 px-3 py-2 text-left hover:border-tejon-emerald"
          @click="emit('open-annotation', ann)"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="min-w-0 flex-1 truncate font-mono font-semibold text-tejon-navy">
              {{ ann.target_kind }}: {{ ann.target_key }}
            </span>
            <span
              v-if="ann.source === 'ai_draft'"
              class="shrink-0 rounded-full bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold text-amber-900"
            >
              {{ t('explorer.aiDraftBadge') }}
            </span>
          </div>
          <p class="mt-1 text-[11px] text-slate-600">{{ ann.notes }}</p>
        </button>
        <ExplorerShowMoreButton
          :shown="limits.annotations"
          :total="results.annotations.length"
          test-id="search-more-annotations"
          @more="limits.annotations += PAGE_SIZE"
        />
      </div>

      <p
        v-if="
          results.objects.length === 0 &&
          results.columns.length === 0 &&
          results.routines.length === 0 &&
          results.annotations.length === 0
        "
        class="text-slate-500"
      >
        {{ t('explorer.noMatches', { query: results.query }) }}
      </p>
    </div>
  </div>
</template>
