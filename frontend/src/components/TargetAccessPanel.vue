<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n, type MessageKey } from '../i18n'
import { getApi, type TargetAccessEntry } from '../types/api'
import { formatPrincipalType } from '../utils/principals'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'

const PAGE_SIZE = 100
const QUICK_MODES = ['all', 'deny', 'direct'] as const
type QuickMode = (typeof QUICK_MODES)[number]
const QUICK_LABELS: Record<QuickMode, MessageKey> = {
  all: 'objectAccess.filterAll',
  deny: 'objectAccess.filterDeny',
  direct: 'objectAccess.filterDirect',
}
const ORIGIN_SCOPES = new Set(['object', 'schema', 'database', 'server', 'implicit_role', 'superuser'])

const props = defineProps<{
  serverId: string
  databaseName: string
  /** Schema-qualified name of the table, view or routine. */
  objectName: string
  kind?: 'object' | 'routine'
}>()

const { t } = useI18n()

const available = typeof getApi().queryTargetAccess === 'function'

const entries = ref<TargetAccessEntry[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const filterText = ref('')
const quick = ref<QuickMode>('all')
const shown = ref(PAGE_SIZE)
let loadSeq = 0

async function load(): Promise<void> {
  const seq = ++loadSeq
  entries.value = []
  error.value = null
  shown.value = PAGE_SIZE
  loading.value = false
  const client = getApi()
  if (!props.serverId || !props.databaseName || !props.objectName || typeof client.queryTargetAccess !== 'function') return
  loading.value = true
  try {
    const res = await client.queryTargetAccess(props.serverId, props.databaseName, props.objectName)
    if (seq === loadSeq) entries.value = res.entries ?? []
  } catch (err) {
    if (seq === loadSeq) error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === loadSeq) loading.value = false
  }
}

watch(() => [props.serverId, props.databaseName, props.objectName], load, { immediate: true })

function isDeny(entry: TargetAccessEntry): boolean {
  return entry.permission.state.toUpperCase().includes('DENY')
}

function isDirect(entry: TargetAccessEntry): boolean {
  return !entry.via_role && !entry.linked_by_name && entry.scope !== 'implicit_role' && entry.scope !== 'superuser'
}

const filtered = computed(() => {
  const needle = filterText.value.trim().toLowerCase()
  return entries.value.filter((entry) => {
    if (quick.value === 'deny' && !isDeny(entry)) return false
    if (quick.value === 'direct' && !isDirect(entry)) return false
    return (
      !needle ||
      `${entry.principal.name} ${entry.permission.permission_name} ${entry.via_role ?? ''}`.toLowerCase().includes(needle)
    )
  })
})
const visible = computed(() => filtered.value.slice(0, shown.value))
watch([filterText, quick], () => {
  shown.value = PAGE_SIZE
})

function originLabel(entry: TargetAccessEntry): string {
  const parts: string[] = []
  if (entry.scope && ORIGIN_SCOPES.has(entry.scope)) parts.push(t(`objectAccess.origin_${entry.scope}` as MessageKey))
  if (entry.via_role) parts.push(t('objectAccess.viaRole', { role: entry.via_role }))
  if (entry.linked_by_name) parts.push(t('objectAccess.linkedLogin'))
  return parts.join(' · ') || '—'
}
</script>

<template>
  <div v-if="available" data-testid="target-access-panel" class="space-y-2 text-xs">
    <p v-if="loading" data-testid="target-access-loading" class="text-[11px] text-slate-500">
      {{ t('objectAccess.loading') }}
    </p>
    <p
      v-else-if="error"
      role="alert"
      data-testid="target-access-error"
      class="rounded border border-red-200 bg-red-50 px-2 py-1 text-[11px] text-red-800"
    >
      {{ error }}
    </p>
    <p v-else-if="entries.length === 0" data-testid="target-access-empty" class="text-[11px] text-slate-500">
      {{ t(`objectAccess.empty_${kind ?? 'object'}`) }}
    </p>
    <template v-else>
      <div class="flex flex-wrap items-center gap-2">
        <input
          v-model="filterText"
          type="search"
          data-testid="target-access-filter"
          :placeholder="t('objectAccess.filterPlaceholder')"
          :aria-label="t('objectAccess.filterPlaceholder')"
          class="min-w-[10rem] flex-1 rounded-lg border border-slate-300 px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
        />
        <div role="group" class="flex flex-wrap gap-1">
          <button
            v-for="mode in QUICK_MODES"
            :key="mode"
            type="button"
            :data-testid="`target-access-quick-${mode}`"
            :aria-pressed="quick === mode"
            class="rounded-full border px-2 py-0.5 text-[11px] font-semibold transition"
            :class="
              quick === mode
                ? 'border-tejon-navy bg-tejon-navy text-white'
                : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
            "
            @click="quick = mode"
          >
            {{ t(QUICK_LABELS[mode]) }}
          </button>
        </div>
        <span data-testid="target-access-count" class="text-[11px] text-slate-500" aria-live="polite">
          {{ t('objectAccess.count', { filtered: filtered.length, total: entries.length }) }}
        </span>
      </div>

      <p v-if="filtered.length === 0" data-testid="target-access-empty-filtered" class="text-[11px] text-slate-500">
        {{ t('objectAccess.emptyFiltered') }}
      </p>
      <div v-else class="overflow-x-auto">
        <table class="w-full text-left text-[11px]">
          <thead class="text-[10px] uppercase tracking-wide text-slate-500">
            <tr>
              <th scope="col" class="px-1.5 py-1 font-semibold">{{ t('objectAccess.colPrincipal') }}</th>
              <th scope="col" class="px-1.5 py-1 font-semibold">{{ t('objectAccess.colPermission') }}</th>
              <th scope="col" class="px-1.5 py-1 font-semibold">{{ t('objectAccess.colOrigin') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(entry, idx) in visible"
              :key="`${entry.principal.id}|${entry.permission.id}|${entry.via_role ?? ''}|${idx}`"
              data-testid="target-access-row"
              class="border-t border-slate-100 align-top"
              :class="isDeny(entry) ? 'bg-red-50' : ''"
            >
              <td class="px-1.5 py-1">
                <strong class="break-all font-mono text-slate-800">{{ entry.principal.name }}</strong>
                <span class="ml-1 text-[10px] text-slate-500">{{ formatPrincipalType(entry.principal.principal_type, t) }}</span>
              </td>
              <td class="px-1.5 py-1">
                <span
                  class="rounded px-1 font-mono text-[10px] font-bold"
                  :class="isDeny(entry) ? 'bg-red-100 text-red-800' : 'bg-emerald-50 text-emerald-800'"
                >{{ entry.permission.state.replace(/_/g, ' ') }}</span>
                <span class="ml-1 font-mono text-slate-800">{{ entry.permission.permission_name }}</span>
              </td>
              <td class="px-1.5 py-1 text-slate-600">{{ originLabel(entry) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <ExplorerShowMoreButton
        :shown="visible.length"
        :total="filtered.length"
        test-id="target-access-more"
        @more="shown += PAGE_SIZE"
      />
    </template>

    <p data-testid="target-access-footnote" class="text-[10px] leading-snug text-slate-500">
      {{ t('objectAccess.footnote') }}
    </p>
  </div>
</template>
