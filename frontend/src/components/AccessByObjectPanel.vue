<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import { getApi, type DatabaseCatalogView, type DatabaseRecord } from '../types/api'
import { isViewObjectType } from '../utils/logbook'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import TargetAccessPanel from './TargetAccessPanel.vue'

const PAGE_SIZE = 100
const SEARCH_DEBOUNCE_MS = 200
const KINDS = ['tables', 'views', 'routines'] as const
type Kind = (typeof KINDS)[number]

const props = defineProps<{
  serverId: string
}>()

const { t } = useI18n()
const serversStore = useServersStore()

const client = getApi()
const available =
  typeof client.listServerDatabases === 'function' &&
  typeof client.listDatabaseCatalog === 'function' &&
  typeof client.queryTargetAccess === 'function'

const databases = ref<DatabaseRecord[]>([])
const databaseId = ref('')
const catalog = ref<DatabaseCatalogView | null>(null)
const loadingCatalog = ref(false)
const error = ref<string | null>(null)
const kind = ref<Kind>('tables')
const searchInput = ref('')
const needle = ref('')
const shown = ref(PAGE_SIZE)
const selectedName = ref('')
let dbSeq = 0
let catalogSeq = 0
let searchTimer: ReturnType<typeof setTimeout> | null = null

watch(
  () => [props.serverId, serversStore.catalogVersion] as const,
  async ([serverId]) => {
    const seq = ++dbSeq
    databases.value = []
    databaseId.value = ''
    error.value = null
    if (!available || !serverId) return
    try {
      const list = (await getApi().listServerDatabases?.(serverId)) ?? []
      if (seq === dbSeq) databases.value = list
    } catch (err) {
      if (seq === dbSeq) error.value = err instanceof Error ? err.message : String(err)
    }
  },
  { immediate: true }
)

watch(databaseId, async (dbId) => {
  const seq = ++catalogSeq
  catalog.value = null
  selectedName.value = ''
  error.value = null
  loadingCatalog.value = false
  if (!dbId) return
  loadingCatalog.value = true
  try {
    const res = (await getApi().listDatabaseCatalog?.(dbId)) ?? null
    if (seq === catalogSeq) catalog.value = res
  } catch (err) {
    if (seq === catalogSeq) error.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === catalogSeq) loadingCatalog.value = false
  }
})

watch(searchInput, (text) => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    needle.value = text.trim().toLowerCase()
  }, SEARCH_DEBOUNCE_MS)
})
onBeforeUnmount(() => {
  if (searchTimer) clearTimeout(searchTimer)
})

watch(kind, () => {
  selectedName.value = ''
})
watch([kind, needle, databaseId], () => {
  shown.value = PAGE_SIZE
})

const selectedDbName = computed(() => databases.value.find((db) => db.id === databaseId.value)?.name ?? '')

const items = computed<string[]>(() => {
  const cat = catalog.value
  if (!cat) return []
  const source =
    kind.value === 'routines'
      ? // Triggers cannot be granted, so they are left out.
        (cat.routines ?? []).filter((rt) => !rt.routine_type.toLowerCase().includes('trig'))
      : (cat.objects ?? []).filter(
          (obj) => !obj.parent_object_id && isViewObjectType(obj.object_type) === (kind.value === 'views')
        )
  const names = source.map((it) => (it.schema_name ? `${it.schema_name}.${it.name}` : it.name))
  return needle.value ? names.filter((name) => name.toLowerCase().includes(needle.value)) : names
})
const visible = computed(() => items.value.slice(0, shown.value))
</script>

<template>
  <section
    v-if="available"
    data-testid="access-by-object-panel"
    class="space-y-3 rounded-xl border border-slate-200 bg-white p-4 text-xs shadow-sm"
  >
    <div>
      <h3 class="text-sm font-bold text-tejon-navy">{{ t('objectAccess.byObjectTitle') }}</h3>
      <p class="text-[11px] text-slate-500">{{ t('objectAccess.byObjectHint') }}</p>
    </div>

    <div class="flex flex-wrap items-center gap-2">
      <label class="inline-flex items-center gap-1.5">
        <span class="font-medium text-slate-600">{{ t('objectAccess.databaseLabel') }}:</span>
        <select
          v-model="databaseId"
          data-testid="access-by-object-db"
          class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-xs text-slate-700 focus:border-tejon-emerald focus:outline-none"
        >
          <option value="">{{ t('objectAccess.databasePlaceholder') }}</option>
          <option v-for="db in databases" :key="db.id" :value="db.id">{{ db.name }}</option>
        </select>
      </label>
      <div role="group" class="flex flex-wrap gap-1">
        <button
          v-for="k in KINDS"
          :key="k"
          type="button"
          :data-testid="`access-by-object-kind-${k}`"
          :aria-pressed="kind === k"
          class="rounded-full border px-2 py-0.5 text-[11px] font-semibold transition"
          :class="
            kind === k
              ? 'border-tejon-navy bg-tejon-navy text-white'
              : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
          "
          @click="kind = k"
        >
          {{ t(`objectAccess.kind_${k}`) }}
        </button>
      </div>
      <input
        v-model="searchInput"
        type="search"
        data-testid="access-by-object-search"
        :placeholder="t('objectAccess.searchPlaceholder')"
        :aria-label="t('objectAccess.searchPlaceholder')"
        class="min-w-[10rem] flex-1 rounded-lg border border-slate-300 px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
      />
    </div>

    <p
      v-if="error"
      role="alert"
      data-testid="access-by-object-error"
      class="rounded border border-red-200 bg-red-50 px-2 py-1 text-[11px] text-red-800"
    >
      {{ error }}
    </p>

    <template v-if="databaseId && !error">
      <p v-if="loadingCatalog" class="text-[11px] text-slate-500">{{ t('objectAccess.loadingCatalog') }}</p>
      <p v-else-if="items.length === 0" data-testid="access-by-object-empty" class="text-[11px] text-slate-500">
        {{ t('objectAccess.emptyCatalog') }}
      </p>
      <template v-else>
        <ul class="max-h-64 divide-y divide-slate-100 overflow-y-auto rounded-lg border border-slate-200">
          <li v-for="(name, idx) in visible" :key="`${name}|${idx}`">
            <button
              type="button"
              data-testid="access-by-object-item"
              :aria-pressed="selectedName === name"
              class="w-full break-all px-2 py-1 text-left font-mono text-[11px] transition"
              :class="selectedName === name ? 'bg-tejon-navy text-white' : 'text-slate-700 hover:bg-slate-100'"
              @click="selectedName = name"
            >
              {{ name }}
            </button>
          </li>
        </ul>
        <ExplorerShowMoreButton
          :shown="visible.length"
          :total="items.length"
          test-id="access-by-object-more"
          @more="shown += PAGE_SIZE"
        />
      </template>
    </template>

    <div v-if="selectedName" class="space-y-2 border-t border-slate-100 pt-3">
      <h4 data-testid="access-by-object-selected" class="break-all font-bold text-tejon-navy">
        {{ t('objectAccess.selectedTitle', { name: selectedName }) }}
      </h4>
      <TargetAccessPanel
        :server-id="serverId"
        :database-name="selectedDbName"
        :object-name="selectedName"
        :kind="kind === 'routines' ? 'routine' : 'object'"
      />
    </div>
  </section>
</template>
