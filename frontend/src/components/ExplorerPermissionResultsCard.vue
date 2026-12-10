<script setup lang="ts">
import { Search, ShieldCheck, X } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import { formatPrincipalType } from '../utils/principals'
import type { PrincipalAccessView, TargetAccessView } from '../types/api'

const props = defineProps<{
  principalAccess: PrincipalAccessView | null
  targetAccess: TargetAccessView | null
  serverName?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const PAGE_SIZE = 200

const { t } = useI18n()
const filterText = ref('')
const limit = ref(PAGE_SIZE)

watch(filterText, () => {
  limit.value = PAGE_SIZE
})

watch(
  () => [props.principalAccess?.principal.id, props.targetAccess?.server_id, props.targetAccess?.db_name, props.targetAccess?.object_name],
  () => {
    filterText.value = ''
    limit.value = PAGE_SIZE
  }
)

const filteredPrincipalPerms = computed(() => {
  const perms = props.principalAccess?.permissions ?? []
  const q = filterText.value.trim().toLowerCase()
  if (!q) return perms
  return perms.filter((p) =>
    `${p.state} ${p.permission_name} ${p.scope_type} ${p.object_name}`.toLowerCase().includes(q)
  )
})

const filteredTargetEntries = computed(() => {
  const entries = props.targetAccess?.entries ?? []
  const q = filterText.value.trim().toLowerCase()
  if (!q) return entries
  return entries.filter((e) =>
    `${e.principal.name} ${e.principal.principal_type} ${e.permission.state} ${e.permission.permission_name} ${e.via_role ?? ''} ${e.permission.object_name}`
      .toLowerCase()
      .includes(q)
  )
})

const totalRows = computed(() => {
  if (props.principalAccess) return props.principalAccess.permissions.length
  if (props.targetAccess) return props.targetAccess.entries.length
  return 0
})

function stateBadgeClass(state: string): string {
  const s = (state || '').trim().toUpperCase()
  if (s === 'DENY') return 'bg-rose-100 text-rose-900'
  if (s === 'GRANT' || s === 'GRANT_WITH_GRANT_OPTION') return 'bg-emerald-100 text-emerald-900'
  return 'bg-slate-100 text-slate-700'
}
</script>

<template>
  <div
    data-testid="permission-results-card"
    class="space-y-4 rounded-xl border border-slate-200 bg-white p-5 shadow-sm"
  >
    <div v-if="principalAccess" class="space-y-4">
      <div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-200 pb-3">
        <div class="min-w-0 space-y-1">
          <div class="flex flex-wrap items-center gap-2">
            <ShieldCheck class="h-4 w-4 shrink-0 text-tejon-emerald" />
            <h3 class="text-base font-bold text-tejon-navy">
              {{ t('permissions.resultsPrincipalTitle', { name: principalAccess.principal.name }) }}
            </h3>
            <span class="rounded bg-slate-100 px-2 py-0.5 text-[11px] font-semibold text-slate-700">
              {{ formatPrincipalType(principalAccess.principal.principal_type, t) }}
            </span>
            <span
              v-if="principalAccess.principal.is_superuser_or_sysadmin"
              class="rounded bg-amber-100 px-2 py-0.5 text-[11px] font-bold text-amber-900"
            >
              {{ t('explorer.adminBadge') }}
            </span>
            <span
              v-if="principalAccess.principal.is_disabled"
              class="rounded bg-rose-100 px-2 py-0.5 text-[11px] font-semibold text-rose-900"
            >
              {{ t('permissions.disabledBadge') }}
            </span>
            <span class="rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-900">
              {{ t('permissions.resultsCountBadge', { count: principalAccess.permissions.length }) }}
            </span>
          </div>

          <div
            v-if="principalAccess.inherited_roles.length > 0"
            class="flex flex-wrap items-center gap-1.5 pt-1 text-xs text-slate-600"
          >
            <span>{{ t('permissions.inheritedRoles', { roles: '' }).replace(/:\s*$/, ':') }}</span>
            <span
              v-for="role in principalAccess.inherited_roles"
              :key="role.id"
              class="rounded-md bg-indigo-50 px-2 py-0.5 font-mono text-[11px] font-semibold text-indigo-800"
            >
              {{ role.name }}
            </span>
          </div>
        </div>

        <button
          type="button"
          data-testid="close-permission-results-btn"
          class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="emit('close')"
        >
          <X class="h-3.5 w-3.5" />
          {{ t('permissions.resultsCloseBtn') }}
        </button>
      </div>

      <div v-if="totalRows > 5" class="relative">
        <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
        <input
          v-model="filterText"
          type="text"
          data-testid="permission-results-filter-input"
          :placeholder="t('permissions.resultsFilterPlaceholder')"
          :aria-label="t('permissions.resultsFilterPlaceholder')"
          class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-3 text-xs focus:border-tejon-emerald focus:outline-none"
        />
      </div>

      <p v-if="principalAccess.permissions.length === 0" class="rounded-lg bg-slate-50 p-4 text-xs text-slate-500">
        {{ t('permissions.noRecordedPerms') }}
      </p>
      <p v-else-if="filteredPrincipalPerms.length === 0" class="rounded-lg bg-slate-50 p-4 text-xs text-slate-500">
        {{ t('permissions.noFilterMatches', { query: filterText.trim() }) }}
      </p>
      <div v-else class="max-h-[420px] overflow-auto rounded-lg border border-slate-200">
        <table class="w-full border-collapse text-left text-xs">
          <thead class="sticky top-0 bg-slate-50 text-[11px] uppercase text-slate-500">
            <tr class="border-b border-slate-200">
              <th class="px-3 py-2">{{ t('permissions.colPermission') }}</th>
              <th class="px-3 py-2">{{ t('permissions.colScope') }}</th>
              <th class="px-3 py-2">{{ t('permissions.colTarget') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="perm in filteredPrincipalPerms.slice(0, limit)"
              :key="perm.id"
              class="border-b border-slate-100 last:border-0 hover:bg-slate-50/70"
            >
              <td class="whitespace-nowrap px-3 py-2">
                <span class="rounded px-1.5 py-0.5 font-mono text-[10px] font-bold" :class="stateBadgeClass(perm.state)">
                  {{ perm.state }}
                </span>{{ ' ' }}<span class="font-mono font-semibold text-tejon-navy">{{ perm.permission_name }}</span>
              </td>
              <td class="whitespace-nowrap px-3 py-2">
                <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-700">
                  {{ perm.scope_type }}
                </span>
              </td>
              <td class="px-3 py-2 font-mono text-slate-700">
                {{ perm.object_name || '—' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ExplorerShowMoreButton
        :shown="limit"
        :total="filteredPrincipalPerms.length"
        test-id="permission-results-more"
        @more="limit += PAGE_SIZE"
      />
    </div>

    <div v-else-if="targetAccess" class="space-y-4">
      <div class="flex flex-wrap items-start justify-between gap-3 border-b border-slate-200 pb-3">
        <div class="min-w-0 space-y-1">
          <div class="flex flex-wrap items-center gap-2">
            <ShieldCheck class="h-4 w-4 shrink-0 text-tejon-emerald" />
            <h3 class="text-base font-bold text-tejon-navy">
              {{ t('permissions.resultsTargetTitle') }}
            </h3>
            <span class="rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-semibold text-emerald-900">
              {{ t('permissions.resultsCountBadge', { count: targetAccess.entries.length }) }}
            </span>
          </div>
          <p class="font-mono text-xs text-slate-600">
            {{ serverName || targetAccess.server_id || t('permissions.allServers') }}
            / {{ targetAccess.db_name || t('permissions.allDatabases') }}
            <span v-if="targetAccess.object_name"> / {{ targetAccess.object_name }}</span>
          </p>
        </div>

        <button
          type="button"
          data-testid="close-permission-results-btn"
          class="inline-flex shrink-0 items-center gap-1 rounded-lg border border-slate-300 bg-white px-2.5 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-50"
          @click="emit('close')"
        >
          <X class="h-3.5 w-3.5" />
          {{ t('permissions.resultsCloseBtn') }}
        </button>
      </div>

      <div v-if="totalRows > 5" class="relative">
        <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
        <input
          v-model="filterText"
          type="text"
          data-testid="permission-results-filter-input"
          :placeholder="t('permissions.resultsFilterPlaceholder')"
          :aria-label="t('permissions.resultsFilterPlaceholder')"
          class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-3 text-xs focus:border-tejon-emerald focus:outline-none"
        />
      </div>

      <p v-if="targetAccess.entries.length === 0" class="rounded-lg bg-slate-50 p-4 text-xs text-slate-500">
        {{ t('permissions.noRecordedPerms') }}
      </p>
      <p v-else-if="filteredTargetEntries.length === 0" class="rounded-lg bg-slate-50 p-4 text-xs text-slate-500">
        {{ t('permissions.noFilterMatches', { query: filterText.trim() }) }}
      </p>
      <div v-else class="max-h-[420px] overflow-auto rounded-lg border border-slate-200">
        <table class="w-full border-collapse text-left text-xs">
          <thead class="sticky top-0 bg-slate-50 text-[11px] uppercase text-slate-500">
            <tr class="border-b border-slate-200">
              <th class="px-3 py-2">{{ t('permissions.colAccount') }}</th>
              <th class="px-3 py-2">{{ t('permissions.colPermission') }}</th>
              <th class="px-3 py-2">{{ t('permissions.colOrigin') }}</th>
              <th class="px-3 py-2">{{ t('permissions.colTarget') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(entry, idx) in filteredTargetEntries.slice(0, limit)"
              :key="idx"
              class="border-b border-slate-100 last:border-0 hover:bg-slate-50/70"
            >
              <td class="px-3 py-2">
                <div class="flex flex-wrap items-center gap-1.5">
                  <span class="font-semibold text-tejon-navy">{{ entry.principal.name }}</span>
                  <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-700">
                    {{ formatPrincipalType(entry.principal.principal_type, t) }}
                  </span>
                  <span
                    v-if="entry.principal.is_superuser_or_sysadmin"
                    class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold text-amber-900"
                  >
                    {{ t('explorer.adminBadge') }}
                  </span>
                </div>
              </td>
              <td class="whitespace-nowrap px-3 py-2">
                <span
                  class="rounded px-1.5 py-0.5 font-mono text-[10px] font-bold"
                  :class="stateBadgeClass(entry.permission.state)"
                >
                  {{ entry.permission.state }}
                </span>{{ ' ' }}<span class="font-mono font-semibold text-tejon-navy">{{ entry.permission.permission_name }}</span>
              </td>
              <td class="whitespace-nowrap px-3 py-2">
                <span
                  v-if="entry.via_role"
                  class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
                >
                  {{ t('permissions.viaRole', { role: entry.via_role }) }}
                </span>
                <span v-else class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600">
                  {{ t('permissions.directAccess') }}
                </span>
              </td>
              <td class="px-3 py-2 font-mono text-slate-700">
                {{ entry.permission.object_name || entry.permission.scope_type }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <ExplorerShowMoreButton
        :shown="limit"
        :total="filteredTargetEntries.length"
        test-id="permission-results-more"
        @more="limit += PAGE_SIZE"
      />
    </div>
  </div>
</template>
