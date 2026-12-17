<script setup lang="ts">
import { BookOpen, Compass, Database, FileCode2, Link2, Sparkles } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import CatalogBookmarkControl from './CatalogBookmarkControl.vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import { formatLocalDateTime } from '../utils/dateFormat'
import { formatDependencyTargetLabel } from '../utils/logbook'
import type {
  CatalogBookmarkRecord,
  CatalogDependencyRecord,
  ObjectDetail,
  ServerView,
} from '../types/api'

const PAGE_SIZE = 100
// Below this a filter box is clutter; above it scanning by eye stops working.
const COLUMN_FILTER_MIN = 12

const props = defineProps<{
  detail: ObjectDetail
  qualifiedObjectName: string
  bookmark: CatalogBookmarkRecord | null
  existingGroups?: string[]
  dependencies?: CatalogDependencyRecord[]
  servers?: ServerView[]
}>()

const emit = defineEmits<{
  (e: 'open-logbook'): void
  (e: 'add-to-basket'): void
  (e: 'create-query'): void
  (e: 'trace-column', columnName: string): void
  (e: 'bookmark-saved', rec: CatalogBookmarkRecord): void
  (e: 'bookmark-deleted', targetKind: string, targetId: string): void
}>()

const { t, locale } = useI18n()
const fmtDate = (raw: string | null | undefined): string => formatLocalDateTime(raw, locale.value)
const columnFilter = ref('')
const columnLimit = ref(PAGE_SIZE)

const filteredColumns = computed(() => {
  const q = columnFilter.value.trim().toLowerCase()
  if (!q) return props.detail.columns
  return props.detail.columns.filter((col) =>
    `${col.name} ${col.data_type || ''} ${col.description || ''}`.toLowerCase().includes(q)
  )
})

const hasUsageData = computed(() => {
  const u = props.detail.usage
  if (!u) return false
  return Boolean(
    u.last_write_at || u.last_read_at || u.ddl_modified_at || u.created_at || u.read_ops > 0 || u.write_ops > 0
  )
})

const usageSince = computed(() => props.detail.usage?.stats_since || props.detail.usage_stats_since || '')

watch(columnFilter, () => {
  columnLimit.value = PAGE_SIZE
})

// Keyed on the object id so a background catalog refresh of the same table keeps the filter.
watch(
  () => props.detail.object.id,
  () => {
    columnFilter.value = ''
    columnLimit.value = PAGE_SIZE
  }
)
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <div class="flex items-center gap-2 text-xs text-slate-500">
          <Database class="h-3.5 w-3.5" />
          <span>{{ detail.server.name }} / {{ detail.database.name }}</span>
          <span>· {{ t('explorer.rowsEstimate', { count: detail.object.row_estimate }) }}</span>
        </div>
        <h3 class="mt-1 text-lg font-bold text-tejon-navy">{{ qualifiedObjectName }}</h3>
        <p v-if="detail.object.description" class="mt-1 text-sm text-slate-700">
          {{ detail.object.description }}
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          data-testid="explorer-create-query-btn"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-tejon-navy hover:bg-slate-50"
          @click="emit('create-query')"
        >
          <FileCode2 class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          {{ t('explorer.queryTableBtn') }}
        </button>
        <button
          type="button"
          data-testid="explorer-open-logbook-btn"
          class="inline-flex items-center gap-1.5 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 text-xs font-semibold text-tejon-navy hover:bg-slate-50"
          @click="emit('open-logbook')"
        >
          <BookOpen class="h-3.5 w-3.5" />
          {{ t('explorer.openInLogbookBtn') }}
        </button>
        <button
          type="button"
          data-testid="explorer-add-basket-btn"
          class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E]"
          @click="emit('add-to-basket')"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('explorer.addToBasket') }}
        </button>
      </div>
    </div>

    <CatalogBookmarkControl
      class="mt-3"
      target-kind="object"
      :target-id="detail.object.id"
      :server-id="detail.server.id"
      :database-id="detail.database.id"
      :label="qualifiedObjectName"
      :bookmark="bookmark"
      :existing-groups="existingGroups"
      @saved="(rec) => emit('bookmark-saved', rec)"
      @deleted="(kind, id) => emit('bookmark-deleted', kind, id)"
    />

    <div
      v-if="detail.usage_captured"
      data-testid="explorer-object-usage-strip"
      class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1.5 rounded-lg border border-slate-200 bg-slate-50/80 px-3 py-2 text-[11px] text-slate-600"
    >
      <template v-if="hasUsageData && detail.usage">
        <span>
          <strong class="font-semibold text-slate-700">{{ t('explorer.usage.lastWrite') }}:</strong>
          {{ fmtDate(detail.usage.last_write_at) || '—' }}
        </span>
        <span>
          <strong class="font-semibold text-slate-700">{{ t('explorer.usage.lastRead') }}:</strong>
          {{ fmtDate(detail.usage.last_read_at) || '—' }}
        </span>
        <span>
          <strong class="font-semibold text-slate-700">{{ t('explorer.usage.ddlModified') }}:</strong>
          {{ fmtDate(detail.usage.ddl_modified_at) || '—' }}
        </span>
        <span v-if="detail.usage.created_at">
          <strong class="font-semibold text-slate-700">{{ t('explorer.usage.created') }}:</strong>
          {{ fmtDate(detail.usage.created_at) }}
        </span>
        <span v-if="detail.usage.read_ops > 0 || detail.usage.write_ops > 0" class="font-mono text-slate-500">
          ({{ t('explorer.usage.opsSummary', { reads: detail.usage.read_ops.toLocaleString(), writes: detail.usage.write_ops.toLocaleString() }) }})
        </span>
      </template>
      <span v-else class="text-slate-500">
        {{ usageSince ? t('explorer.usage.noneSince', { since: fmtDate(usageSince) }) : t('explorer.usage.none') }}
      </span>
      <span v-if="hasUsageData && usageSince" class="ml-auto text-[10px] text-slate-400">
        {{ t('explorer.usage.since', { since: fmtDate(usageSince) }) }}
      </span>
    </div>

    <div
      v-if="dependencies && dependencies.length > 0"
      data-testid="explorer-declared-deps"
      class="mt-3 rounded-lg border border-slate-200 bg-slate-50/70 p-3 text-xs"
    >
      <div class="flex items-center justify-between gap-2">
        <span class="inline-flex items-center gap-1.5 font-semibold text-tejon-navy">
          <Link2 class="h-3.5 w-3.5 text-tejon-emerald-dark" />
          {{ t('explorer.declaredDepsTitle', { count: dependencies.length }) }}
        </span>
        <button
          type="button"
          class="text-[11px] font-semibold text-tejon-emerald-dark hover:underline"
          @click="emit('open-logbook')"
        >
          {{ t('explorer.openInLogbookBtn') }} →
        </button>
      </div>
      <ul class="mt-1.5 space-y-1">
        <li
          v-for="dep in dependencies"
          :key="dep.id"
          class="flex flex-wrap items-center gap-1.5 text-[11px] text-slate-700"
        >
          <span class="rounded bg-white px-1.5 py-0.5 font-mono text-[10px] font-semibold text-slate-600 ring-1 ring-slate-200">
            {{ dep.target_kind }}
          </span>
          <span class="font-mono font-medium text-tejon-navy">
            {{ formatDependencyTargetLabel(dep, servers ?? []) }}
          </span>
          <span v-if="dep.notes" class="text-slate-600">— {{ dep.notes }}</span>
        </li>
      </ul>
    </div>

    <div class="mt-4 flex flex-wrap items-center justify-between gap-2">
      <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-500">
        {{ t('explorer.columns', { count: detail.columns.length }) }}
      </h4>
      <input
        v-if="detail.columns.length > COLUMN_FILTER_MIN"
        v-model="columnFilter"
        type="text"
        data-testid="explorer-detail-column-filter"
        :placeholder="t('mapInspector.filterColumnsPlaceholder')"
        :aria-label="t('mapInspector.filterColumnsPlaceholder')"
        class="w-full max-w-xs rounded-lg border border-slate-300 px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
      />
    </div>

    <p v-if="filteredColumns.length === 0 && detail.columns.length > 0" class="mt-2 text-xs text-slate-500">
      {{ t('mapInspector.noColumnsFiltered') }}
    </p>

    <div v-else class="mt-2 overflow-x-auto">
      <table class="w-full border-collapse text-left text-xs">
        <thead>
          <tr class="border-b border-slate-200 text-[11px] uppercase text-slate-500">
            <th class="py-2 pr-3">{{ t('explorer.colHeader') }}</th>
            <th class="py-2 pr-3">{{ t('explorer.typeHeader') }}</th>
            <th class="py-2 pr-3">{{ t('explorer.rulesHeader') }}</th>
            <th class="py-2 pr-3">{{ t('explorer.nativeDescHeader') }}</th>
            <th class="py-2 text-right">{{ t('explorer.columnTrace.header') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="col in filteredColumns.slice(0, columnLimit)"
            :key="col.id"
            class="border-b border-slate-100 align-top"
          >
            <td class="py-2 pr-3 font-mono font-semibold text-tejon-navy">
              <span v-if="col.is_pk" class="mr-1 rounded bg-amber-100 px-1 text-[10px] text-amber-800">PK</span>
              {{ col.name }}
            </td>
            <td class="py-2 pr-3 font-mono text-slate-600">
              {{ col.data_type }}
              <span class="text-[10px] text-slate-400">{{ col.is_nullable ? 'NULL' : 'NOT NULL' }}</span>
            </td>
            <td class="py-2 pr-3 text-slate-700">
              <span v-if="col.check_or_enum_values" class="rounded bg-indigo-50 px-1.5 py-0.5 font-mono text-[11px] text-indigo-800">
                {{ col.check_or_enum_values }}
              </span>
              <span v-if="col.default_expr" class="ml-1 text-[11px] text-slate-500">
                DEFAULT {{ col.default_expr }}
              </span>
            </td>
            <td class="py-2 pr-3 text-slate-700">{{ col.description || '—' }}</td>
            <td class="py-2 text-right">
              <button
                type="button"
                :data-testid="`explorer-trace-col-${col.name}`"
                :title="t('explorer.columnTrace.btnTooltip', { column: col.name })"
                :aria-label="t('explorer.columnTrace.btnTooltip', { column: col.name })"
                class="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] font-semibold text-tejon-navy hover:border-tejon-emerald hover:bg-emerald-50"
                @click="emit('trace-column', col.name)"
              >
                <Compass class="h-3 w-3 text-tejon-emerald-dark" aria-hidden="true" />
                {{ t('explorer.columnTrace.btn') }}
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <ExplorerShowMoreButton
      class="mt-2"
      :shown="columnLimit"
      :total="filteredColumns.length"
      test-id="explorer-detail-columns-more"
      @more="columnLimit += PAGE_SIZE"
    />
  </div>
</template>
