<script setup lang="ts">
import { CheckCircle2, ChevronDown, ChevronRight, Code2, Columns3, Database, Search, Table2 } from 'lucide-vue-next'
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from '../i18n'
import { api, type DatabaseMatchCandidate, type MatchDatabasesResult, type ServerView } from '../types/api'
import { useDiscardedDbs } from '../utils/discardedDbs'

const props = defineProps<{
  servers?: ServerView[]
}>()

const emit = defineEmits<{
  (e: 'select-object', id: string): void
  (e: 'open-routine', id: string, ctx: { serverId: string; databaseId: string; databaseName: string }): void
}>()

const { t } = useI18n()
const { isDiscarded, toggleDiscarded } = useDiscardedDbs()

const rawTerms = ref('')
const serverId = ref('')
const hideDiscarded = ref(false)
const searching = ref(false)
const error = ref('')
const result = ref<MatchDatabasesResult | null>(null)
const localServers = ref<ServerView[]>([])
const expanded = reactive<Record<string, boolean>>({})

const serverOptions = computed(() => (props.servers && props.servers.length > 0 ? props.servers : localServers.value))

onMounted(async () => {
  if (!props.servers || props.servers.length === 0) {
    try {
      localServers.value = (await api.listServers()) ?? []
    } catch {
      // Non-fatal
    }
  }
})

async function runMatch(): Promise<void> {
  if (!rawTerms.value.trim()) return
  searching.value = true
  error.value = ''
  try {
    const res = await api.matchDatabasesByIdentifiers({
      raw_terms: rawTerms.value,
      server_id: serverId.value,
    })
    result.value = res
    // Auto-expand top 2 candidates for immediate column/type inspection
    for (const k of Object.keys(expanded)) delete expanded[k]
    res.candidates.slice(0, 2).forEach((c) => {
      expanded[c.database_id] = true
    })
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    searching.value = false
  }
}

const visibleCandidates = computed<DatabaseMatchCandidate[]>(() => {
  const list = result.value?.candidates ?? []
  if (!hideDiscarded.value) return list
  return list.filter((c) => !isDiscarded(c.server_id, c.database_name))
})

const discardedHiddenCount = computed(() => {
  const total = result.value?.candidates.length ?? 0
  return total - visibleCandidates.value.length
})

function toggleExpand(dbId: string): void {
  expanded[dbId] = !expanded[dbId]
}

function openMatch(cand: DatabaseMatchCandidate, m: DatabaseMatchCandidate['matches'][number]): void {
  if (m.routine_id) {
    emit('open-routine', m.routine_id, {
      serverId: cand.server_id,
      databaseId: cand.database_id,
      databaseName: cand.database_name,
    })
  } else if (m.object_id) {
    emit('select-object', m.object_id)
  }
}
</script>

<template>
  <section
    data-testid="db-matcher-panel"
    class="rounded-xl border border-tejon-emerald/30 bg-emerald-50/20 p-4 shadow-sm"
  >
    <div class="flex flex-wrap items-start justify-between gap-2">
      <div>
        <h3 class="flex items-center gap-2 text-sm font-bold text-tejon-navy">
          <Database class="h-4 w-4 text-tejon-emerald-dark" />
          {{ t('matcher.title') }}
        </h3>
        <p class="mt-0.5 text-xs text-slate-600">{{ t('matcher.subtitle') }}</p>
      </div>
      <label class="inline-flex items-center gap-1.5 text-xs text-slate-700">
        <input v-model="hideDiscarded" type="checkbox" data-testid="db-matcher-hide-discarded" />
        {{ t('matcher.hideDiscarded') }}
      </label>
    </div>

    <div class="mt-3 grid grid-cols-1 gap-2 md:grid-cols-12">
      <textarea
        v-model="rawTerms"
        rows="3"
        data-testid="db-matcher-input"
        :placeholder="t('matcher.placeholder')"
        class="rounded-lg border border-slate-300 bg-white px-3 py-2 font-mono text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none md:col-span-8"
      />
      <div class="flex flex-col justify-between gap-2 md:col-span-4">
        <select
          v-model="serverId"
          data-testid="db-matcher-server-select"
          :aria-label="t('matcher.serverFilter')"
          class="rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-xs text-slate-800"
        >
          <option value="">{{ t('matcher.allServers') }}</option>
          <option v-for="srv in serverOptions" :key="srv.id" :value="srv.id">
            {{ srv.name }} ({{ srv.engine }})
          </option>
        </select>
        <button
          type="button"
          data-testid="db-matcher-run-btn"
          :disabled="searching || !rawTerms.trim()"
          class="inline-flex items-center justify-center gap-1.5 rounded-lg bg-tejon-emerald-dark px-3 py-2 text-xs font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
          @click="runMatch"
        >
          <Search class="h-3.5 w-3.5" />
          {{ searching ? t('common.searching') : t('matcher.runBtn') }}
        </button>
      </div>
    </div>

    <p v-if="error" role="alert" class="mt-2 rounded bg-red-50 px-3 py-1.5 text-xs text-red-700">{{ error }}</p>

    <div v-if="result" class="mt-4 space-y-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-600">
        <span>
          {{ t('matcher.summary', { terms: result.terms.length, count: visibleCandidates.length }) }}
        </span>
        <span v-if="discardedHiddenCount > 0" class="text-[11px] text-slate-500">
          {{ t('matcher.hiddenDiscardedNote', { count: discardedHiddenCount }) }}
        </span>
      </div>

      <div
        v-if="result.terms_truncated || result.candidates_truncated"
        data-testid="matcher-truncated-warning"
        class="space-y-1 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-[11px] text-amber-950"
      >
        <p v-if="result.terms_truncated">
          {{
            t('matcher.termsTruncatedWarn', {
              shown: result.terms.length,
              total: result.total_terms_input ?? result.terms.length,
              max: result.max_terms ?? 80,
            })
          }}
        </p>
        <p v-if="result.candidates_truncated">
          {{
            t('matcher.candidatesTruncatedWarn', {
              shown: result.candidates.length,
              total: result.total_candidates ?? result.candidates.length,
              max: result.max_candidates ?? 60,
            })
          }}
        </p>
      </div>

      <p
        v-if="visibleCandidates.length === 0"
        data-testid="db-matcher-empty"
        class="rounded-lg border border-slate-200 bg-white px-3 py-3 text-xs text-slate-500"
      >
        {{ t('matcher.noMatches') }}
      </p>

      <div
        v-for="cand in visibleCandidates"
        :key="cand.database_id"
        :data-testid="`db-matcher-candidate-${cand.database_id}`"
        class="rounded-lg border border-slate-200 bg-white p-3 transition-opacity"
        :class="isDiscarded(cand.server_id, cand.database_name) ? 'opacity-60' : ''"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex min-w-0 items-center gap-2">
            <button
              type="button"
              class="rounded p-0.5 text-slate-500 hover:bg-slate-100"
              :aria-expanded="Boolean(expanded[cand.database_id])"
              @click="toggleExpand(cand.database_id)"
            >
              <component :is="expanded[cand.database_id] ? ChevronDown : ChevronRight" class="h-4 w-4" />
            </button>
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-1.5">
                <span
                  class="font-bold text-tejon-navy"
                  :class="isDiscarded(cand.server_id, cand.database_name) ? 'line-through text-slate-500' : ''"
                >
                  {{ cand.server_name }} / {{ cand.database_name }}
                </span>
                <span class="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] uppercase text-slate-600">
                  {{ cand.engine }}
                </span>
                <span
                  class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-bold"
                  :class="
                    cand.coverage_pct === 100
                      ? 'bg-emerald-100 text-emerald-800'
                      : cand.coverage_pct >= 60
                        ? 'bg-amber-100 text-amber-800'
                        : 'bg-slate-100 text-slate-700'
                  "
                >
                  <CheckCircle2 v-if="cand.coverage_pct === 100" class="h-3 w-3" />
                  {{ cand.matched_terms_count }}/{{ cand.total_terms_count }} ({{ cand.coverage_pct }}%)
                </span>
              </div>
              <div class="mt-0.5 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[11px] text-slate-500">
                <span>
                  {{ t('explorer.usage.lastWrite') }}:
                  <strong class="font-medium text-slate-700">{{ cand.usage?.last_write_at || '—' }}</strong>
                </span>
                <span>
                  {{ t('explorer.usage.lastRead') }}:
                  <strong class="font-medium text-slate-700">{{ cand.usage?.last_read_at || '—' }}</strong>
                </span>
                <span v-if="cand.usage?.ddl_modified_at">
                  {{ t('explorer.usage.ddlModified') }}:
                  <strong class="font-medium text-slate-700">{{ cand.usage.ddl_modified_at }}</strong>
                </span>
              </div>
            </div>
          </div>

          <label class="inline-flex cursor-pointer items-center gap-1.5 rounded border border-slate-200 px-2 py-1 text-[11px] font-medium text-slate-700 hover:bg-slate-50">
            <input
              type="checkbox"
              :checked="isDiscarded(cand.server_id, cand.database_name)"
              :data-testid="`db-matcher-discard-${cand.database_id}`"
              @change="toggleDiscarded(cand.server_id, cand.database_name)"
            />
            {{ isDiscarded(cand.server_id, cand.database_name) ? t('matcher.discardedLabel') : t('matcher.discardBtn') }}
          </label>
        </div>

        <div v-if="cand.missing_terms.length > 0" class="mt-2 flex flex-wrap items-center gap-1 text-[11px]">
          <span class="font-medium text-slate-500">{{ t('matcher.missingTerms') }}:</span>
          <span
            v-for="mt in cand.missing_terms"
            :key="mt"
            class="rounded bg-rose-50 px-1.5 py-0.5 font-mono text-[10px] text-rose-700"
          >
            {{ mt }}
          </span>
        </div>

        <div v-if="expanded[cand.database_id]" class="mt-2.5 divide-y divide-slate-100 rounded border border-slate-100 bg-slate-50/60">
          <button
            v-for="(m, idx) in cand.matches"
            :key="`${m.term}-${idx}`"
            type="button"
            class="flex w-full flex-wrap items-center justify-between gap-2 px-2.5 py-1.5 text-left text-xs hover:bg-emerald-50/50"
            @click="openMatch(cand, m)"
          >
            <span class="flex min-w-0 items-center gap-1.5">
              <Columns3 v-if="m.kind === 'column'" class="h-3.5 w-3.5 shrink-0 text-amber-600" />
              <Code2 v-else-if="m.kind === 'routine'" class="h-3.5 w-3.5 shrink-0 text-indigo-600" />
              <Table2 v-else class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" />
              <span class="font-mono text-slate-800">
                {{ m.schema_name ? `${m.schema_name}.` : '' }}{{ m.object_name }}<template v-if="m.column_name">.<strong>{{ m.column_name }}</strong></template>
              </span>
              <span
                class="rounded px-1 py-0.5 text-[10px] font-medium"
                :class="m.match_type === 'exact' ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-200 text-slate-600'"
              >
                {{ m.match_type === 'exact' ? t('matcher.exact') : t('matcher.partial') }}
              </span>
            </span>

            <span v-if="m.kind === 'column'" class="flex flex-wrap items-center gap-1.5 text-[10px]">
              <span class="rounded bg-slate-200/80 px-1.5 py-0.5 font-mono font-semibold text-slate-800">
                {{ m.data_type || '—' }}
              </span>
              <span v-if="m.is_pk" class="rounded bg-amber-100 px-1 py-0.5 font-bold text-amber-800">PK</span>
              <span class="text-slate-500">{{ m.is_nullable ? 'NULL' : 'NOT NULL' }}</span>
              <span v-if="m.default_expr" class="font-mono text-slate-500">DEFAULT {{ m.default_expr }}</span>
              <span v-if="m.check_or_enum_values" class="rounded bg-indigo-50 px-1.5 py-0.5 font-mono text-indigo-700">
                {{ m.check_or_enum_values }}
              </span>
            </span>
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
