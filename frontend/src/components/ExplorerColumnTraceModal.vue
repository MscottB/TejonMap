<script setup lang="ts">
import { ArrowRight, Code2, Compass, Database, GitFork, KeyRound, RefreshCw, Table2, X } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useModalA11y } from '../composables/useModalA11y'
import { useI18n } from '../i18n'
import type { ColumnUsageReport } from '../types/api'

const PAGE_SIZE = 20

const props = defineProps<{
  open: boolean
  columnName: string
  qualifiedTableName: string
  loading: boolean
  error: string | null
  report: ColumnUsageReport | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'retry'): void
  (e: 'open-object', objectId: string): void
  (
    e: 'open-routine',
    routineId: string,
    ctx: { serverId: string; databaseId: string; databaseName: string }
  ): void
}>()

const { t } = useI18n()
const dialogRef = ref<HTMLElement | null>(null)
const sharedLimit = ref(PAGE_SIZE)
const routineLimit = ref(PAGE_SIZE)

useModalA11y({
  open: () => props.open,
  containerRef: dialogRef,
  onClose: () => emit('close'),
})

watch(
  () => [props.open, props.report?.object_id, props.report?.column.name],
  () => {
    sharedLimit.value = PAGE_SIZE
    routineLimit.value = PAGE_SIZE
  }
)

const displayTitle = computed(() => {
  if (props.report) {
    const tbl = props.report.schema_name
      ? `${props.report.schema_name}.${props.report.object_name}`
      : props.report.object_name
    return `${tbl}.${props.report.column.name}`
  }
  return props.qualifiedTableName ? `${props.qualifiedTableName}.${props.columnName}` : props.columnName
})

const hasLookupSection = computed(
  () => Boolean(props.report && (props.report.outgoing_fks.length > 0 || props.report.lookup_candidates.length > 0))
)

const hasAnyUsage = computed(() => {
  const r = props.report
  if (!r) return false
  return (
    r.outgoing_fks.length > 0 ||
    r.incoming_fks.length > 0 ||
    r.lookup_candidates.length > 0 ||
    r.shared_columns.length > 0 ||
    r.routine_hits.length > 0
  )
})

function qualifiedName(schema: string, name: string): string {
  return schema ? `${schema}.${name}` : name
}

function lookupReasonLabel(reason: string): string {
  switch (reason) {
    case 'routine_join':
      return t('explorer.columnTrace.reasonRoutineJoin')
    case 'same_column_pk':
      return t('explorer.columnTrace.reasonSameColumnPk')
    default:
      return t('explorer.columnTrace.reasonTableNameMatch')
  }
}

function lookupReasonClass(reason: string): string {
  switch (reason) {
    case 'routine_join':
      return 'bg-emerald-100 text-emerald-900'
    case 'same_column_pk':
      return 'bg-sky-100 text-sky-900'
    default:
      return 'bg-amber-100 text-amber-900'
  }
}
</script>

<template>
  <div
    v-if="open"
    data-testid="column-trace-modal"
    class="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs"
    @click.self="emit('close')"
  >
    <div
      ref="dialogRef"
      role="dialog"
      aria-modal="true"
      aria-labelledby="column-trace-modal-title"
      tabindex="-1"
      class="flex max-h-[88vh] w-full max-w-3xl flex-col overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl focus:outline-none"
    >
      <div class="flex items-start justify-between gap-3 border-b border-slate-200 bg-slate-50/80 px-5 py-3.5">
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <Compass class="h-4 w-4 shrink-0 text-tejon-emerald-dark" aria-hidden="true" />
            <h3 id="column-trace-modal-title" class="truncate font-mono text-sm font-bold text-tejon-navy">
              {{ displayTitle }}
            </h3>
            <span
              v-if="report?.column.is_pk"
              class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold text-amber-900"
            >
              PK
            </span>
            <span
              v-if="report?.column.data_type"
              class="rounded bg-slate-200/80 px-1.5 py-0.5 font-mono text-[10px] font-medium text-slate-700"
            >
              {{ report.column.data_type }}
            </span>
          </div>
          <p class="mt-0.5 text-xs text-slate-600">
            {{
              report
                ? `${report.server_name} / ${report.database_name} · ${t('explorer.columnTrace.subtitle')}`
                : t('explorer.columnTrace.subtitle')
            }}
          </p>
        </div>
        <button
          type="button"
          data-testid="column-trace-close-btn"
          :aria-label="t('common.close')"
          :title="t('common.close')"
          class="rounded-lg p-1.5 text-slate-500 hover:bg-slate-200/70 hover:text-tejon-navy"
          @click="emit('close')"
        >
          <X class="h-4 w-4" />
        </button>
      </div>

      <div class="min-h-0 flex-1 space-y-4 overflow-y-auto p-5 text-xs">
        <div
          v-if="loading"
          data-testid="column-trace-loading"
          class="rounded-xl border border-slate-200 bg-slate-50 p-6 text-center text-slate-600"
        >
          {{ t('explorer.columnTrace.loading') }}
        </div>

        <div
          v-else-if="error"
          role="alert"
          data-testid="column-trace-error"
          class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-red-800"
        >
          <span class="min-w-0 flex-1 break-words">{{ error }}</span>
          <button
            type="button"
            data-testid="column-trace-retry-btn"
            class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-red-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-red-800 hover:bg-red-100"
            @click="emit('retry')"
          >
            <RefreshCw class="h-3 w-3" />
            {{ t('common.retry') }}
          </button>
        </div>

        <template v-else-if="report">
          <!-- Column rules / native description / logbook notes -->
          <div
            v-if="report.column.check_or_enum_values || report.column.description || report.annotations.length > 0"
            data-testid="column-trace-meta"
            class="space-y-1.5 rounded-xl border border-slate-200 bg-slate-50/70 p-3"
          >
            <p v-if="report.column.check_or_enum_values" class="text-[11px] text-slate-700">
              <strong class="font-semibold text-tejon-navy">{{ t('explorer.rulesHeader') }}:</strong>
              <span class="ml-1 rounded bg-indigo-50 px-1.5 py-0.5 font-mono text-indigo-900">
                {{ report.column.check_or_enum_values }}
              </span>
            </p>
            <p v-if="report.column.description" class="text-[11px] text-slate-700">
              <strong class="font-semibold text-tejon-navy">{{ t('explorer.nativeDescHeader') }}:</strong>
              {{ report.column.description }}
            </p>
            <div v-for="ann in report.annotations" :key="ann.id" class="text-[11px] text-slate-700">
              <strong class="font-semibold text-tejon-emerald-dark">{{ t('explorer.columnTrace.logbookNote') }}:</strong>
              {{ ann.notes }}
            </div>
          </div>

          <p
            v-if="!hasAnyUsage"
            data-testid="column-trace-empty"
            class="rounded-xl border border-dashed border-slate-200 bg-slate-50/60 p-6 text-center text-slate-500"
          >
            {{ t('explorer.columnTrace.empty') }}
          </p>

          <!-- Section 1: Outgoing FKs & Inferred Lookup / Catalog Origin Tables -->
          <section v-if="hasLookupSection" data-testid="column-trace-lookups" class="space-y-2">
            <div class="flex items-center gap-1.5">
              <KeyRound class="h-3.5 w-3.5 text-tejon-emerald-dark" aria-hidden="true" />
              <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-600">
                {{
                  t('explorer.columnTrace.lookupsTitle', {
                    count: report.outgoing_fks.length + report.lookup_candidates.length,
                  })
                }}
              </h4>
            </div>

            <div class="space-y-2">
              <div
                v-for="fk in report.outgoing_fks"
                :key="`fk-out-${fk.constraint_name}-${fk.object_id}-${fk.column_name}`"
                class="rounded-xl border border-emerald-200 bg-emerald-50/50 p-3"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="min-w-0 space-y-0.5">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span class="rounded-full bg-emerald-600 px-2 py-0.5 text-[10px] font-bold text-white">
                        {{ t('explorer.columnTrace.declaredFkBadge') }}
                      </span>
                      <span class="font-mono font-bold text-tejon-navy">
                        {{ qualifiedName(fk.schema_name, fk.object_name) }}.{{ fk.column_name }}
                      </span>
                      <span class="text-[10px] text-slate-500">({{ fk.constraint_name }})</span>
                    </div>
                    <div v-if="fk.descriptive_columns?.length" class="flex flex-wrap items-center gap-1 pt-0.5">
                      <span class="text-[10px] font-semibold text-slate-500">
                        {{ t('explorer.columnTrace.descriptiveColsLabel') }}:
                      </span>
                      <span
                        v-for="dc in fk.descriptive_columns"
                        :key="dc"
                        class="rounded bg-white px-1.5 py-0.5 font-mono text-[10px] font-semibold text-tejon-navy ring-1 ring-emerald-200"
                      >
                        {{ dc }}
                      </span>
                    </div>
                  </div>
                  <button
                    type="button"
                    :data-testid="`column-trace-open-obj-${fk.object_id}`"
                    class="inline-flex shrink-0 items-center gap-1 rounded-lg bg-tejon-navy px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-slate-800"
                    @click="emit('open-object', fk.object_id)"
                  >
                    {{ t('explorer.columnTrace.openTableBtn') }}
                    <ArrowRight class="h-3 w-3" />
                  </button>
                </div>
              </div>

              <div
                v-for="cand in report.lookup_candidates"
                :key="`cand-${cand.object_id}`"
                :data-testid="`column-trace-candidate-${cand.object_id}`"
                class="rounded-xl border border-slate-200 bg-white p-3 shadow-2xs"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="min-w-0 space-y-0.5">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span
                        class="rounded-full px-2 py-0.5 text-[10px] font-bold"
                        :class="lookupReasonClass(cand.reason)"
                      >
                        {{ lookupReasonLabel(cand.reason) }}
                      </span>
                      <span class="font-mono font-bold text-tejon-navy">
                        {{ qualifiedName(cand.schema_name, cand.object_name) }}
                        <span v-if="cand.matched_column" class="font-normal text-slate-600">
                          .{{ cand.matched_column }}
                        </span>
                      </span>
                      <span
                        v-if="!cand.same_database"
                        class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600"
                      >
                        {{ cand.database_name }}
                      </span>
                    </div>
                    <p v-if="cand.via_routine" class="text-[11px] text-slate-600">
                      {{ t('explorer.columnTrace.viaRoutineHint', { routine: cand.via_routine }) }}
                    </p>
                    <div v-if="cand.descriptive_columns?.length" class="flex flex-wrap items-center gap-1 pt-0.5">
                      <span class="text-[10px] font-semibold text-slate-500">
                        {{ t('explorer.columnTrace.descriptiveColsLabel') }}:
                      </span>
                      <span
                        v-for="dc in cand.descriptive_columns"
                        :key="dc"
                        class="rounded bg-slate-50 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-tejon-navy ring-1 ring-slate-200"
                      >
                        {{ dc }}
                      </span>
                    </div>
                  </div>
                  <button
                    type="button"
                    :data-testid="`column-trace-open-obj-${cand.object_id}`"
                    class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-tejon-navy bg-white px-2.5 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-50"
                    @click="emit('open-object', cand.object_id)"
                  >
                    {{ t('explorer.columnTrace.openTableBtn') }}
                    <ArrowRight class="h-3 w-3" />
                  </button>
                </div>
              </div>
            </div>
          </section>

          <!-- Section 2: Incoming FKs -->
          <section v-if="report.incoming_fks.length > 0" data-testid="column-trace-incoming-fks" class="space-y-1.5">
            <div class="flex items-center gap-1.5">
              <GitFork class="h-3.5 w-3.5 text-indigo-600" aria-hidden="true" />
              <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-600">
                {{ t('explorer.columnTrace.incomingFksTitle', { count: report.incoming_fks.length }) }}
              </h4>
            </div>
            <div class="space-y-1">
              <button
                v-for="fk in report.incoming_fks"
                :key="`fk-in-${fk.constraint_name}-${fk.object_id}-${fk.column_name}`"
                type="button"
                class="flex w-full items-center justify-between gap-2 rounded-lg border border-slate-200 px-3 py-1.5 text-left hover:border-tejon-emerald hover:bg-emerald-50/40"
                @click="emit('open-object', fk.object_id)"
              >
                <span class="min-w-0 truncate font-mono font-semibold text-tejon-navy">
                  {{ qualifiedName(fk.schema_name, fk.object_name) }}.{{ fk.column_name }}
                </span>
                <span class="shrink-0 text-[10px] text-slate-500">{{ fk.constraint_name }}</span>
              </button>
            </div>
          </section>

          <!-- Section 3: Other tables/views with the same column -->
          <section v-if="report.shared_columns.length > 0" data-testid="column-trace-shared" class="space-y-1.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-1.5">
                <Table2 class="h-3.5 w-3.5 text-amber-600" aria-hidden="true" />
                <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-600">
                  {{ t('explorer.columnTrace.sharedTitle', { count: report.total_shared_columns }) }}
                </h4>
              </div>
              <span
                v-if="report.total_shared_columns > report.shared_columns.length"
                class="text-[10px] text-amber-800"
              >
                {{
                  t('explorer.columnTrace.showingCapHint', {
                    shown: report.shared_columns.length,
                    total: report.total_shared_columns,
                  })
                }}
              </span>
            </div>
            <div class="space-y-1">
              <button
                v-for="sh in report.shared_columns.slice(0, sharedLimit)"
                :key="`sh-${sh.object_id}-${sh.column_name}`"
                type="button"
                :data-testid="`column-trace-shared-obj-${sh.object_id}`"
                class="flex w-full items-center justify-between gap-2 rounded-lg border border-slate-200 px-3 py-1.5 text-left hover:border-tejon-emerald hover:bg-emerald-50/40"
                @click="emit('open-object', sh.object_id)"
              >
                <span class="flex min-w-0 items-center gap-1.5">
                  <span v-if="sh.is_pk" class="shrink-0 rounded bg-amber-100 px-1 text-[10px] font-bold text-amber-900">
                    PK
                  </span>
                  <span class="truncate font-mono font-medium text-tejon-navy">
                    {{ qualifiedName(sh.schema_name, sh.object_name) }}
                  </span>
                </span>
                <span class="flex shrink-0 items-center gap-1.5">
                  <span
                    class="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px] font-medium"
                    :class="sh.same_database ? 'bg-emerald-50 text-tejon-emerald-dark' : 'bg-slate-100 text-slate-600'"
                  >
                    <Database class="h-2.5 w-2.5" aria-hidden="true" />
                    {{
                      sh.same_database
                        ? t('explorer.columnTrace.sameDbBadge')
                        : sh.same_server
                          ? sh.database_name
                          : `${sh.server_name} / ${sh.database_name}`
                    }}
                  </span>
                  <span class="font-mono text-[10px] text-slate-500">{{ sh.data_type }}</span>
                </span>
              </button>
            </div>
            <ExplorerShowMoreButton
              :shown="sharedLimit"
              :total="report.shared_columns.length"
              test-id="column-trace-shared-more"
              @more="sharedLimit += PAGE_SIZE"
            />
          </section>

          <!-- Section 4: Routines using this column -->
          <section v-if="report.routine_hits.length > 0" data-testid="column-trace-routines" class="space-y-1.5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-1.5">
                <Code2 class="h-3.5 w-3.5 text-indigo-600" aria-hidden="true" />
                <h4 class="text-[11px] font-bold uppercase tracking-wide text-slate-600">
                  {{ t('explorer.columnTrace.routinesTitle', { count: report.total_routine_hits }) }}
                </h4>
              </div>
              <span
                v-if="report.total_routine_hits > report.routine_hits.length"
                class="text-[10px] text-amber-800"
              >
                {{
                  t('explorer.columnTrace.showingCapHint', {
                    shown: report.routine_hits.length,
                    total: report.total_routine_hits,
                  })
                }}
              </span>
            </div>
            <div class="space-y-2">
              <div
                v-for="hit in report.routine_hits.slice(0, routineLimit)"
                :key="hit.routine_id"
                class="rounded-lg border border-slate-200 bg-slate-50 p-2.5"
              >
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="font-mono font-bold text-tejon-navy">
                      {{ qualifiedName(hit.schema_name, hit.routine_name) }}
                    </span>
                    <span class="rounded bg-slate-200 px-1.5 py-0.5 text-[10px] uppercase text-slate-700">
                      {{ hit.routine_type }}
                    </span>
                    <span
                      class="rounded-full px-2 py-0.5 text-[10px] font-bold"
                      :class="hit.access_kind === 'WRITE' ? 'bg-rose-100 text-rose-800' : 'bg-sky-100 text-sky-800'"
                    >
                      {{ hit.access_kind }}
                    </span>
                    <span
                      v-if="hit.has_conditional_logic"
                      class="rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-bold text-amber-900"
                    >
                      {{ t('explorer.conditionalBadge') }}
                    </span>
                    <span
                      v-if="!hit.direct_table_match"
                      class="rounded bg-slate-200/80 px-1.5 py-0.5 text-[10px] text-slate-600"
                    >
                      {{ t('explorer.columnTrace.columnOnlyMatchBadge') }}
                    </span>
                  </div>
                  <button
                    type="button"
                    :data-testid="`column-trace-open-rt-${hit.routine_id}`"
                    class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-tejon-navy bg-white px-2 py-0.5 text-[11px] font-semibold text-tejon-navy hover:bg-slate-100"
                    @click="
                      emit('open-routine', hit.routine_id, {
                        serverId: report.server_id,
                        databaseId: report.database_id,
                        databaseName: report.database_name,
                      })
                    "
                  >
                    <Code2 class="h-3 w-3" />
                    {{ t('explorer.viewSqlBtn') }}
                  </button>
                </div>
                <ul v-if="hit.snippets?.length" class="mt-1.5 space-y-1">
                  <li
                    v-for="(snip, idx) in hit.snippets"
                    :key="idx"
                    class="rounded bg-white px-2 py-1 font-mono text-[11px] text-slate-700"
                  >
                    {{ snip }}
                  </li>
                </ul>
              </div>
            </div>
            <ExplorerShowMoreButton
              :shown="routineLimit"
              :total="report.routine_hits.length"
              test-id="column-trace-routines-more"
              @more="routineLimit += PAGE_SIZE"
            />
          </section>
        </template>
      </div>
    </div>
  </div>
</template>
