<script setup lang="ts">
import { BookOpen, Check, Copy, Play, ShieldCheck, Sparkles } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { formatPrincipalType } from '../utils/principals'
import {
  getApi,
  type CatalogBookmarkRecord,
  type RoutineRecord,
  type TargetAccessEntry,
} from '../types/api'
import CatalogBookmarkControl from './CatalogBookmarkControl.vue'

interface SqlToken {
  text: string
  highlight: boolean
}

const props = defineProps<{
  routine: RoutineRecord
  serverId?: string
  databaseId?: string
  databaseName?: string
  bookmark?: CatalogBookmarkRecord | null
}>()

const emit = defineEmits<{
  (e: 'add-to-basket', id: string, label: string): void
  (e: 'bookmark-saved', rec: CatalogBookmarkRecord): void
  (e: 'bookmark-deleted', targetKind: string, targetId: string): void
  (e: 'create-query', routine: RoutineRecord, recommendedAccount: string): void
  (e: 'open-logbook'): void
}>()

const { t } = useI18n()

const accessEntries = ref<TargetAccessEntry[]>([])
const accessLoading = ref(false)
let accessSeq = 0

const qualifiedName = computed(() =>
  props.routine.schema_name ? `${props.routine.schema_name}.${props.routine.name}` : props.routine.name
)

const isEncryptedWithoutSource = computed(
  () => props.routine.is_encrypted && !(props.routine.definition ?? '').trim()
)

const highlightedSqlTokens = computed<SqlToken[]>(() => {
  const src = props.routine.definition ?? ''
  if (!src) return []
  const ident = '(?:\\[[^\\]]+\\]|"[^"]+"|[A-Za-z_@#][A-Za-z0-9_@#$]*)'
  const extPattern = new RegExp(
    `(?:\\b(?:OPENQUERY|OPENROWSET|DBLINK(?:_EXEC|_CONNECT|_SEND_QUERY)?)\\s*\\([^)]*\\)|${ident}\\s*\\.\\s*(?:${ident})?\\s*\\.\\s*(?:${ident})?\\s*\\.\\s*${ident})`,
    'gi'
  )
  const tokens: SqlToken[] = []
  let lastIdx = 0
  let match: RegExpExecArray | null
  while ((match = extPattern.exec(src)) !== null) {
    if (match.index > lastIdx) {
      tokens.push({ text: src.slice(lastIdx, match.index), highlight: false })
    }
    tokens.push({ text: match[0], highlight: true })
    lastIdx = match.index + match[0].length
  }
  if (lastIdx < src.length) {
    tokens.push({ text: src.slice(lastIdx), highlight: false })
  }
  return tokens
})

const lineCount = computed(() => (props.routine.definition ?? '').split('\n').length)
const lineNumbers = computed(() => Array.from({ length: lineCount.value }, (_, i) => i + 1).join('\n'))
const extRefCount = computed(() => highlightedSqlTokens.value.filter((tok) => tok.highlight).length)

const copied = ref(false)
async function copySql() {
  try {
    await navigator.clipboard.writeText(props.routine.definition ?? '')
    copied.value = true
    setTimeout(() => (copied.value = false), 1500)
  } catch {
    copied.value = false
  }
}

const recommendedAccount = computed(() => {
  if (props.bookmark?.recommended_account) return props.bookmark.recommended_account
  // Fixed roles and superusers reach everything; they are not an account to suggest for this routine.
  const grant = accessEntries.value.find(
    (e) => !e.permission.state.toUpperCase().includes('DENY') && e.scope !== 'implicit_role' && e.scope !== 'superuser'
  )
  return grant?.principal.name ?? ''
})

watch(
  () => [props.serverId, props.databaseName, props.routine.id],
  async ([serverId, dbName]) => {
    accessEntries.value = []
    const client = getApi()
    if (!serverId || !dbName || typeof client.queryTargetAccess !== 'function') return
    const seq = ++accessSeq
    accessLoading.value = true
    try {
      const res = await client.queryTargetAccess(serverId, dbName, qualifiedName.value)
      if (seq !== accessSeq) return
      accessEntries.value = res.entries ?? []
    } catch {
      if (seq === accessSeq) accessEntries.value = []
    } finally {
      if (seq === accessSeq) accessLoading.value = false
    }
  },
  { immediate: true }
)
</script>

<template>
  <div data-testid="routine-source-card" class="space-y-3 rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
    <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 pb-3">
      <div>
        <div class="flex flex-wrap items-center gap-2">
          <h4 class="text-sm font-bold text-tejon-navy">
            {{ t('routine.sqlViewerTitle', { name: qualifiedName }) }}
          </h4>
          <span
            v-if="isEncryptedWithoutSource"
            data-testid="routine-encrypted-badge"
            class="rounded-full border border-amber-300 bg-amber-50 px-2 py-0.5 text-[11px] font-semibold text-amber-800"
          >
            {{ t('routine.encryptedBadge') }}
          </span>
        </div>
        <p class="text-xs text-slate-500">
          {{ routine.signature || routine.routine_type }}
          <span v-if="routine.description"> · {{ routine.description }}</span>
        </p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="serverId && (databaseId || routine.database_id)"
          type="button"
          data-testid="routine-open-logbook-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-tejon-navy bg-white px-3 py-1.5 text-xs font-semibold text-tejon-navy hover:bg-slate-50"
          @click="emit('open-logbook')"
        >
          <BookOpen class="h-3.5 w-3.5" />
          {{ t('routine.openInLogbookBtn') }}
        </button>
        <button
          type="button"
          data-testid="routine-create-query-btn"
          class="inline-flex items-center gap-1 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-tejon-navy hover:bg-slate-50"
          @click="emit('create-query', routine, recommendedAccount)"
        >
          <Play class="h-3.5 w-3.5 text-tejon-emerald" />
          {{ t('bookmarks.createQueryBtn') }}
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1 rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-[#07663E]"
          @click="emit('add-to-basket', routine.id, routine.name)"
        >
          <Sparkles class="h-3.5 w-3.5" />
          {{ t('routine.addToBasketBtn') }}
        </button>
      </div>
    </div>

    <CatalogBookmarkControl
      target-kind="routine"
      :target-id="routine.id"
      :server-id="serverId"
      :database-id="databaseId ?? routine.database_id"
      :label="qualifiedName"
      :bookmark="bookmark"
      @saved="(rec) => emit('bookmark-saved', rec)"
      @deleted="(kind, id) => emit('bookmark-deleted', kind, id)"
    />

    <div data-testid="routine-access-panel" class="rounded-lg border border-slate-200 bg-slate-50 p-3 text-xs">
      <div class="flex items-center gap-1.5 font-semibold text-tejon-navy">
        <ShieldCheck class="h-3.5 w-3.5 text-tejon-emerald" />
        <span>{{ t('bookmarks.directAccessTitle') }}</span>
      </div>
      <p v-if="accessLoading" class="mt-1.5 text-[11px] text-slate-500">
        {{ t('bookmarks.directAccessLoading') }}
      </p>
      <p v-else-if="accessEntries.length === 0" class="mt-1.5 text-[11px] text-slate-500">
        {{ t('bookmarks.directAccessEmpty') }}
      </p>
      <div v-else class="mt-2 flex flex-wrap gap-1.5">
        <span
          v-for="(entry, idx) in accessEntries"
          :key="`${entry.principal.id}-${entry.permission.id}-${idx}`"
          class="inline-flex items-center gap-1 rounded border px-2 py-0.5 text-[11px]"
          :class="
            entry.permission.state.toUpperCase().includes('DENY')
              ? 'border-red-200 bg-red-50 text-red-800'
              : 'border-emerald-200 bg-white text-slate-800'
          "
        >
          <strong class="font-mono">{{ entry.principal.name }}</strong>
          <span class="text-[10px] text-slate-500">{{ formatPrincipalType(entry.principal.principal_type, t) }}</span>
          <span class="rounded bg-slate-100 px-1 font-mono text-[10px]">
            {{ entry.permission.state }} {{ entry.permission.permission_name }}
          </span>
          <span v-if="entry.via_role" class="text-[10px] text-indigo-700">({{ entry.via_role }})</span>
        </span>
      </div>
    </div>

    <div
      v-if="isEncryptedWithoutSource"
      data-testid="routine-encrypted-notice"
      class="rounded-lg border border-amber-200 bg-amber-50/70 p-4 text-xs text-amber-900"
    >
      <p class="font-semibold">{{ t('routine.encryptedBadge') }}</p>
      <p class="mt-1 text-amber-800">
        {{ t('routine.encryptedNoticeDetail') }}
      </p>
    </div>

    <div v-else class="overflow-hidden rounded-lg bg-slate-950">
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-slate-800 px-3 py-1.5 text-[11px] text-slate-300">
        <span data-testid="routine-source-meta">
          {{ t('routine.sourceMeta', { lines: lineCount }) }}
          <span v-if="extRefCount > 0" class="ml-2 rounded bg-amber-400/25 px-1.5 py-0.5 font-semibold text-amber-200">
            {{ t('routine.extRefsLegend', { count: extRefCount }) }}
          </span>
        </span>
        <button
          type="button"
          data-testid="routine-copy-sql-btn"
          class="inline-flex items-center gap-1 rounded border border-slate-700 px-2 py-0.5 font-semibold text-slate-200 hover:bg-slate-800"
          @click="copySql"
        >
          <component :is="copied ? Check : Copy" class="h-3 w-3" aria-hidden="true" />
          <span aria-live="polite">{{ copied ? t('common.copied') : t('routine.copySqlBtn') }}</span>
        </button>
      </div>
      <div class="flex max-h-[60vh] overflow-auto text-xs leading-relaxed">
        <pre aria-hidden="true" class="sticky left-0 select-none bg-slate-950 px-3 py-4 text-right text-slate-400">{{ lineNumbers }}</pre>
        <pre class="flex-1 py-4 pr-4 text-slate-100"><code><span
          v-for="(tok, idx) in highlightedSqlTokens"
          :key="idx"
          :data-testid="tok.highlight ? 'sp-ext-ref-highlight' : undefined"
          :class="tok.highlight ? 'rounded bg-amber-400/25 px-1 font-semibold text-amber-200 underline decoration-amber-400' : ''"
        >{{ tok.text }}</span></code></pre>
      </div>
    </div>
  </div>
</template>
