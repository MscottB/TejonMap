<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Database, Search, X } from 'lucide-vue-next'
import { useI18n } from '../i18n'
import type { PrincipalDatabaseAccess } from '../types/api'
import { accessLevelRank } from '../utils/roleDescriptions'

type DbSortKey = 'level' | 'name' | 'routines' | 'permissions'

const DB_PAGE = 100
const LEVEL_ORDER = ['admin', 'write', 'execute', 'read', 'no_login', 'deny_only', 'none'] as const

const props = defineProps<{
  databases: PrincipalDatabaseAccess[]
  activeDbName: string
  levelLabel: (level: string) => string
  levelBadgeClass: (level: string) => string
}>()

const emit = defineEmits<{
  (e: 'select-db', dbName: string): void
}>()

const { t } = useI18n()
const nameCollator = new Intl.Collator(undefined, { sensitivity: 'base', numeric: true })

const searchQuery = ref('')
const levelFilter = ref<string>('all')
const sortKey = ref<DbSortKey>('level')
const pageLimit = ref(DB_PAGE)

watch(
  () => props.databases,
  () => {
    pageLimit.value = DB_PAGE
  }
)

watch([searchQuery, levelFilter, sortKey], () => {
  pageLimit.value = DB_PAGE
})

const levelCounts = computed<Array<{ level: string; count: number }>>(() => {
  const counts = new Map<string, number>()
  for (const dba of props.databases) {
    counts.set(dba.access_level, (counts.get(dba.access_level) ?? 0) + 1)
  }
  const out: Array<{ level: string; count: number }> = []
  for (const lv of LEVEL_ORDER) {
    const c = counts.get(lv) ?? 0
    if (c > 0) out.push({ level: lv, count: c })
  }
  return out
})

const hasFilter = computed(() => Boolean(searchQuery.value.trim()) || levelFilter.value !== 'all')

const filteredDatabases = computed<PrincipalDatabaseAccess[]>(() => {
  const q = searchQuery.value.trim().toLowerCase()
  const lv = levelFilter.value
  const list = props.databases.filter((dba) => {
    if (lv !== 'all' && dba.access_level !== lv) return false
    if (!q) return true
    if (dba.database_name.toLowerCase().includes(q)) return true
    return dba.roles.some((r) => r.toLowerCase().includes(q))
  })

  return [...list].sort((a, b) => {
    switch (sortKey.value) {
      case 'name':
        return nameCollator.compare(a.database_name, b.database_name)
      case 'routines':
        return b.routine_count - a.routine_count || nameCollator.compare(a.database_name, b.database_name)
      case 'permissions':
        return b.permission_count - a.permission_count || nameCollator.compare(a.database_name, b.database_name)
      default:
        return (
          accessLevelRank(a.access_level) - accessLevelRank(b.access_level) ||
          nameCollator.compare(a.database_name, b.database_name)
        )
    }
  })
})

const visibleDatabases = computed(() => filteredDatabases.value.slice(0, pageLimit.value))

function clearFilters(): void {
  searchQuery.value = ''
  levelFilter.value = 'all'
}
</script>

<template>
  <div class="space-y-2.5 text-xs">
    <p v-if="databases.length === 0" class="py-6 text-center text-[11px] text-slate-500">
      {{ t('access.noDbAccess') }}
    </p>

    <template v-else>
      <!-- Level Summary & Filter Pills -->
      <div class="flex flex-wrap items-center gap-1.5" role="group" :aria-label="t('access.dbBreakdownTitle')">
        <button
          type="button"
          data-testid="access-db-level-all"
          :aria-pressed="levelFilter === 'all'"
          class="rounded-full border px-2 py-0.5 text-[11px] font-semibold transition-colors"
          :class="
            levelFilter === 'all'
              ? 'border-tejon-navy bg-tejon-navy text-white'
              : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-100'
          "
          @click="levelFilter = 'all'"
        >
          {{ t('access.dbAllLevels', { count: databases.length }) }}
        </button>
        <button
          v-for="item in levelCounts"
          :key="item.level"
          type="button"
          :data-testid="`access-db-level-${item.level}`"
          :aria-pressed="levelFilter === item.level"
          class="rounded-full border px-2 py-0.5 text-[11px] font-semibold transition-colors"
          :class="
            levelFilter === item.level
              ? 'border-tejon-navy bg-tejon-navy text-white'
              : levelBadgeClass(item.level)
          "
          @click="levelFilter = levelFilter === item.level ? 'all' : item.level"
        >
          {{ levelLabel(item.level) }} ({{ item.count }})
        </button>
      </div>

      <!-- Search + Sort Toolbar -->
      <div class="flex flex-wrap items-center gap-2">
        <div class="relative min-w-[160px] flex-1">
          <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
          <input
            v-model="searchQuery"
            data-testid="access-db-breakdown-search"
            type="text"
            :placeholder="t('access.dbSearchPlaceholder')"
            class="w-full rounded-lg border border-slate-300 bg-white py-1 pl-7 pr-2.5 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          />
        </div>
        <select
          v-model="sortKey"
          data-testid="access-db-breakdown-sort"
          :aria-label="t('access.dbSortLabel')"
          class="rounded-lg border border-slate-300 bg-white px-2 py-1 text-[11px] font-medium text-slate-700"
        >
          <option value="level">{{ t('access.dbSortLevel') }}</option>
          <option value="name">{{ t('access.dbSortName') }}</option>
          <option value="routines">{{ t('access.dbSortRoutines') }}</option>
          <option value="permissions">{{ t('access.dbSortPerms') }}</option>
        </select>
      </div>

      <!-- Count + Clear -->
      <div class="flex items-center justify-between gap-2 text-[11px] text-slate-500">
        <span data-testid="access-db-breakdown-count" class="tabular-nums">
          {{
            hasFilter
              ? t('access.dbFilteredCount', { filtered: filteredDatabases.length, total: databases.length })
              : t('access.dbShowingCount', { shown: visibleDatabases.length, total: databases.length })
          }}
        </span>
        <button
          v-if="hasFilter"
          type="button"
          data-testid="access-db-breakdown-clear"
          class="inline-flex items-center gap-1 font-semibold text-tejon-navy hover:underline"
          @click="clearFilters"
        >
          <X class="h-3 w-3" />
          {{ t('access.clearFilters') }}
        </button>
      </div>

      <!-- Compact Scrollable Table -->
      <div class="overflow-hidden rounded-lg border border-slate-200">
        <div class="max-h-[290px] overflow-auto">
          <table class="w-full border-collapse text-left text-xs">
            <thead class="sticky top-0 z-10 border-b border-slate-200 bg-slate-50 text-[10px] font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th class="px-2.5 py-1.5">{{ t('access.dbColName') }}</th>
                <th class="px-2 py-1.5">{{ t('access.colLevel') }}</th>
                <th class="px-2 py-1.5">{{ t('access.dbColRoles') }}</th>
                <th class="px-2.5 py-1.5 text-right">{{ t('access.dbColCounts') }}</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-slate-100">
              <tr v-if="filteredDatabases.length === 0">
                <td colspan="4" class="px-3 py-5 text-center text-[11px] text-slate-500">
                  {{ t('access.noDbAccess') }}
                </td>
              </tr>
              <tr
                v-for="dba in visibleDatabases"
                :key="dba.database_name"
                :data-testid="`access-db-row-${dba.database_name}`"
                tabindex="0"
                class="cursor-pointer transition-colors hover:bg-slate-50 focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-tejon-emerald"
                :class="activeDbName === dba.database_name ? 'bg-emerald-50/90' : ''"
                @click="emit('select-db', dba.database_name)"
                @keydown.enter.self="emit('select-db', dba.database_name)"
                @keydown.space.self.prevent="emit('select-db', dba.database_name)"
              >
                <td class="px-2.5 py-1.5 align-middle">
                  <div class="flex items-center gap-1.5 font-mono text-[11px] font-semibold text-tejon-navy">
                    <Database class="h-3 w-3 shrink-0 text-tejon-emerald" />
                    <span class="truncate" :title="dba.database_name">{{ dba.database_name }}</span>
                  </div>
                </td>
                <td class="whitespace-nowrap px-2 py-1.5 align-middle">
                  <span
                    class="inline-block rounded-full border px-1.5 py-0.5 text-[10px] font-semibold"
                    :class="levelBadgeClass(dba.access_level)"
                  >
                    {{ levelLabel(dba.access_level) }}
                  </span>
                </td>
                <td class="px-2 py-1.5 align-middle">
                  <div v-if="dba.roles.length > 0" class="flex flex-wrap items-center gap-1" :title="dba.roles.join(', ')">
                    <span
                      v-for="r in dba.roles.slice(0, 2)"
                      :key="r"
                      class="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-700"
                    >
                      {{ r }}
                    </span>
                    <span
                      v-if="dba.roles.length > 2"
                      class="rounded bg-slate-200 px-1 py-0.5 text-[10px] font-semibold text-slate-600"
                    >
                      +{{ dba.roles.length - 2 }}
                    </span>
                  </div>
                  <span v-else class="text-[10px] text-slate-400">—</span>
                </td>
                <td class="whitespace-nowrap px-2.5 py-1.5 text-right align-middle font-mono text-[10px] text-slate-600">
                  <span>{{ dba.permission_count }}</span>
                  <span class="mx-0.5 text-slate-300">/</span>
                  <span>{{ dba.routine_count }} SP</span>
                  <span
                    v-if="dba.deny_count > 0"
                    class="ml-1 rounded bg-rose-100 px-1 py-0.5 text-[9px] font-bold text-rose-800"
                  >
                    DENY
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
          <button
            v-if="filteredDatabases.length > visibleDatabases.length"
            type="button"
            data-testid="access-db-show-more"
            class="w-full border-t border-slate-200 bg-slate-50 px-3 py-1.5 text-[11px] font-semibold text-tejon-navy hover:bg-slate-100"
            @click="pageLimit += DB_PAGE"
          >
            {{ t('access.showMore', { count: Math.min(DB_PAGE, filteredDatabases.length - visibleDatabases.length) }) }}
          </button>
        </div>
      </div>

      <p class="text-[10px] text-slate-400">{{ t('access.dbClickHint') }}</p>
    </template>
  </div>
</template>
