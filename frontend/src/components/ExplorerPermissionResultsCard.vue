<script setup lang="ts">
import { Search, ShieldCheck, X } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import { formatPrincipalType } from '../utils/principals'
import {
  groupPermissionsByCategory,
  groupTargetAccessByCategory,
  isRolePrincipalType,
  permissionCategoryStyle,
} from '../utils/permissionGroups'
import { describeRoleMeaning } from '../utils/roleDescriptions'
import type { PrincipalAccessView, TargetAccessView } from '../types/api'

const props = defineProps<{
  principalAccess: PrincipalAccessView | null
  targetAccess: TargetAccessView | null
  serverName?: string
  engine?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const PAGE_SIZE = 200

const { t } = useI18n()
const filterText = ref('')
const limit = ref(PAGE_SIZE)
const groupLimits = ref<Record<string, number>>({})
const viewStyle = ref<'grouped' | 'table'>('grouped')

function groupLimitFor(category: string): number {
  return groupLimits.value[category] ?? PAGE_SIZE
}

function showMoreInGroup(category: string): void {
  groupLimits.value = {
    ...groupLimits.value,
    [category]: groupLimitFor(category) + PAGE_SIZE,
  }
}

watch(filterText, () => {
  limit.value = PAGE_SIZE
  groupLimits.value = {}
})

watch(
  () => [props.principalAccess?.principal.id, props.targetAccess?.server_id, props.targetAccess?.db_name, props.targetAccess?.object_name],
  () => {
    filterText.value = ''
    limit.value = PAGE_SIZE
    groupLimits.value = {}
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

// N3: classify ALL filtered rows BEFORE paginating so DENY rows are never cut off and counts use totals.
const groupedPrincipalPerms = computed(() =>
  groupPermissionsByCategory(filteredPrincipalPerms.value)
)

const tablePrincipalPerms = computed(() => {
  const denyRows = filteredPrincipalPerms.value.filter((p) => (p.state || '').trim().toUpperCase().includes('DENY'))
  const otherRows = filteredPrincipalPerms.value.filter((p) => !(p.state || '').trim().toUpperCase().includes('DENY'))
  return {
    rows: [...denyRows, ...otherRows.slice(0, limit.value)],
    denyCount: denyRows.length,
    nonDenyTotal: otherRows.length,
    shownTotal: denyRows.length + Math.min(limit.value, otherRows.length),
  }
})

const principalOwnRoleMeaning = computed(() => {
  const prin = props.principalAccess?.principal
  if (!prin || !isRolePrincipalType(prin.principal_type)) return null
  return describeRoleMeaning(prin.name, t, props.engine, prin.database_id ? 'database' : 'server')
})

const inheritedRoleNotes = computed(() => {
  const roles = props.principalAccess?.inherited_roles ?? []
  const out: Array<{ name: string; meaning: string }> = []
  const seen = new Set<string>()
  for (const r of roles) {
    const low = r.name.toLowerCase()
    if (seen.has(low)) continue
    const meaning = describeRoleMeaning(r.name, t, props.engine, r.database_id ? 'database' : 'server')
    if (meaning) {
      seen.add(low)
      out.push({ name: r.name, meaning })
    }
  }
  return out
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

// N3: group ALL filtered target entries BEFORE paginating.
const groupedTargetEntries = computed(() =>
  groupTargetAccessByCategory(filteredTargetEntries.value, t, props.engine)
)

const tableTargetEntries = computed(() => {
  const denyRows = filteredTargetEntries.value.filter((e) => (e.permission.state || '').trim().toUpperCase().includes('DENY'))
  const otherRows = filteredTargetEntries.value.filter((e) => !(e.permission.state || '').trim().toUpperCase().includes('DENY'))
  return {
    rows: [...denyRows, ...otherRows.slice(0, limit.value)],
    denyCount: denyRows.length,
    nonDenyTotal: otherRows.length,
    shownTotal: denyRows.length + Math.min(limit.value, otherRows.length),
  }
})

const totalRows = computed(() => {
  if (props.principalAccess) return props.principalAccess.permissions.length
  if (props.targetAccess) return props.targetAccess.entries.length
  return 0
})

function stateBadgeClass(state: string): string {
  const s = (state || '').trim().toUpperCase()
  if (s.includes('DENY')) return 'bg-rose-100 text-rose-900'
  if (s.startsWith('GRANT')) return 'bg-emerald-100 text-emerald-900'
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
              {{
                filterText.trim()
                  ? t('permissions.filteredSummary', { filtered: filteredPrincipalPerms.length, total: principalAccess.permissions.length })
                  : t('permissions.resultsCountBadge', { count: principalAccess.permissions.length })
              }}
            </span>
          </div>

          <p
            v-if="principalOwnRoleMeaning"
            data-testid="permission-role-meaning"
            class="mt-1 rounded-lg border border-emerald-200 bg-emerald-50/70 px-2.5 py-1.5 text-[11px] text-emerald-950"
          >
            {{ principalOwnRoleMeaning }}
          </p>

          <div
            v-if="principalAccess.inherited_roles.length > 0"
            class="space-y-1 pt-1 text-xs text-slate-600"
          >
            <div class="flex flex-wrap items-center gap-1.5">
              <span>{{ t('permissions.inheritedRoles', { roles: '' }).replace(/:\s*$/, ':') }}</span>
              <span
                v-for="role in principalAccess.inherited_roles"
                :key="role.id"
                :title="describeRoleMeaning(role.name, t, props.engine, role.database_id ? 'database' : 'server') ?? undefined"
                class="rounded-md bg-indigo-50 px-2 py-0.5 font-mono text-[11px] font-semibold text-indigo-800"
              >
                {{ role.name }}
              </span>
            </div>
            <ul v-if="inheritedRoleNotes.length > 0" class="space-y-0.5 text-[11px] text-slate-500">
              <li v-for="note in inheritedRoleNotes" :key="note.name">
                <strong class="font-mono text-indigo-900">{{ note.name }}:</strong> {{ note.meaning }}
              </li>
            </ul>
          </div>
        </div>

        <div class="flex shrink-0 flex-wrap items-center gap-1.5">
          <div v-if="principalAccess.permissions.length > 0" class="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
            <button
              type="button"
              data-testid="permission-view-grouped"
              class="rounded-md px-2 py-0.5 font-semibold transition"
              :class="viewStyle === 'grouped' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:text-tejon-navy'"
              @click="viewStyle = 'grouped'"
            >
              {{ t('permissions.viewGrouped') }}
            </button>
            <button
              type="button"
              data-testid="permission-view-table"
              class="rounded-md px-2 py-0.5 font-semibold transition"
              :class="viewStyle === 'table' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:text-tejon-navy'"
              @click="viewStyle = 'table'"
            >
              {{ t('permissions.viewTable') }}
            </button>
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

      <!-- Grouped View (default) -->
      <div v-else-if="viewStyle === 'grouped'" class="max-h-[460px] space-y-3 overflow-auto pr-0.5">
        <div
          v-for="group in groupedPrincipalPerms"
          :key="group.category"
          :data-testid="`perm-group-${group.category}`"
          class="overflow-hidden rounded-lg border bg-white"
          :class="permissionCategoryStyle(group.category).borderClass"
        >
          <div
            class="flex flex-wrap items-center justify-between gap-2 border-b px-3 py-2"
            :class="[permissionCategoryStyle(group.category).headerClass, permissionCategoryStyle(group.category).borderClass]"
          >
            <div class="space-y-0.5">
              <div class="flex items-center gap-2">
                <span
                  class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wide"
                  :class="permissionCategoryStyle(group.category).badgeClass"
                >
                  {{ t(permissionCategoryStyle(group.category).titleKey) }}
                </span>
                <span class="text-[11px] font-semibold opacity-80">
                  {{ t('permissions.groupItemsCount', { count: group.permissions.length }) }}
                </span>
              </div>
              <p class="text-[11px] opacity-85">
                {{ t(permissionCategoryStyle(group.category).meaningKey) }}
              </p>
            </div>
          </div>
          <div class="divide-y divide-slate-100 text-xs">
            <div
              v-for="perm in (group.category === 'deny' ? group.permissions : group.permissions.slice(0, groupLimitFor(group.category)))"
              :key="perm.id"
              class="flex flex-wrap items-center justify-between gap-2 px-3 py-1.5 hover:bg-slate-50/70"
            >
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="rounded px-1.5 py-0.5 font-mono text-[10px] font-bold" :class="stateBadgeClass(perm.state)">
                  {{ perm.state }} {{ perm.permission_name }}
                </span>
                <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600">
                  {{ perm.scope_type }}
                </span>
              </div>
              <span class="font-mono text-[11px] text-slate-700">{{ perm.object_name || '—' }}</span>
            </div>
          </div>
          <div
            v-if="group.category !== 'deny' && group.permissions.length > groupLimitFor(group.category)"
            class="border-t border-slate-100 px-3 py-2"
          >
            <ExplorerShowMoreButton
              :shown="groupLimitFor(group.category)"
              :total="group.permissions.length"
              :test-id="`permission-group-more-${group.category}`"
              @more="showMoreInGroup(group.category)"
            />
          </div>
        </div>
      </div>

      <!-- Detailed Flat Table View -->
      <div v-else class="space-y-2">
        <div class="max-h-[420px] overflow-auto rounded-lg border border-slate-200">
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
                v-for="perm in tablePrincipalPerms.rows"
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
          :shown="tablePrincipalPerms.shownTotal"
          :total="filteredPrincipalPerms.length"
          test-id="permission-results-more"
          @more="limit += PAGE_SIZE"
        />
      </div>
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

        <div class="flex shrink-0 flex-wrap items-center gap-1.5">
          <div v-if="targetAccess.entries.length > 0" class="inline-flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px]">
            <button
              type="button"
              data-testid="permission-view-grouped"
              class="rounded-md px-2 py-0.5 font-semibold transition"
              :class="viewStyle === 'grouped' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:text-tejon-navy'"
              @click="viewStyle = 'grouped'"
            >
              {{ t('permissions.viewGrouped') }}
            </button>
            <button
              type="button"
              data-testid="permission-view-table"
              class="rounded-md px-2 py-0.5 font-semibold transition"
              :class="viewStyle === 'table' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:text-tejon-navy'"
              @click="viewStyle = 'table'"
            >
              {{ t('permissions.viewTable') }}
            </button>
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

      <!-- Grouped Target Access View (default) -->
      <div v-else-if="viewStyle === 'grouped'" class="max-h-[460px] space-y-3 overflow-auto pr-0.5">
        <div
          v-for="group in groupedTargetEntries"
          :key="group.category"
          :data-testid="`target-perm-group-${group.category}`"
          class="overflow-hidden rounded-lg border bg-white"
          :class="permissionCategoryStyle(group.category).borderClass"
        >
          <div
            class="flex flex-wrap items-center justify-between gap-2 border-b px-3 py-2"
            :class="[permissionCategoryStyle(group.category).headerClass, permissionCategoryStyle(group.category).borderClass]"
          >
            <div class="space-y-0.5">
              <div class="flex items-center gap-2">
                <span
                  class="rounded px-1.5 py-0.5 text-[10px] font-bold uppercase tracking-wide"
                  :class="permissionCategoryStyle(group.category).badgeClass"
                >
                  {{ t(permissionCategoryStyle(group.category).titleKey) }}
                </span>
                <span class="text-[11px] font-semibold opacity-80">
                  {{ t('permissions.groupPrincipalsCount', { count: group.totalPrincipals }) }}
                </span>
              </div>
              <p class="text-[11px] opacity-85">
                {{ t(permissionCategoryStyle(group.category).meaningKey) }}
              </p>
            </div>
          </div>

          <div class="space-y-2.5 p-3 text-xs">
            <div v-if="group.accounts.length > 0" class="space-y-1.5">
              <p class="text-[10px] font-bold uppercase tracking-wide text-slate-400">
                {{ t('permissions.sectionAccounts', { count: group.accounts.length }) }}
              </p>
              <div class="space-y-1">
                <div
                  v-for="acc in (group.category === 'deny' ? group.accounts : group.accounts.slice(0, groupLimitFor(`target-acc-${group.category}`)))"
                  :key="acc.principal.id || acc.principal.name"
                  class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50/60 px-2.5 py-1.5"
                >
                  <div class="flex flex-wrap items-center gap-1.5">
                    <span class="font-mono font-semibold text-tejon-navy">{{ acc.principal.name }}</span>
                    <span class="rounded bg-white px-1.5 py-0.5 text-[10px] font-medium text-slate-600 ring-1 ring-slate-200">
                      {{ formatPrincipalType(acc.principal.principal_type, t) }}
                    </span>
                    <span
                      v-if="acc.principal.is_superuser_or_sysadmin"
                      class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold text-amber-900"
                    >
                      {{ t('explorer.adminBadge') }}
                    </span>
                    <span
                      v-for="via in acc.viaRoles"
                      :key="via"
                      class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] font-semibold text-indigo-800"
                    >
                      {{ t('permissions.viaRole', { role: via }) }}
                    </span>
                  </div>
                  <div class="flex flex-wrap items-center gap-1">
                    <span
                      v-for="p in acc.permissions"
                      :key="`${p.state}-${p.name}`"
                      class="rounded px-1.5 py-0.5 font-mono text-[10px] font-bold"
                      :class="stateBadgeClass(p.state)"
                    >
                      {{ p.state }} {{ p.name }}
                    </span>
                  </div>
                </div>
              </div>
              <ExplorerShowMoreButton
                v-if="group.category !== 'deny' && group.accounts.length > groupLimitFor(`target-acc-${group.category}`)"
                :shown="groupLimitFor(`target-acc-${group.category}`)"
                :total="group.accounts.length"
                :test-id="`target-group-acc-more-${group.category}`"
                @more="showMoreInGroup(`target-acc-${group.category}`)"
              />
            </div>

            <div v-if="group.roles.length > 0" class="space-y-1.5">
              <p class="text-[10px] font-bold uppercase tracking-wide text-slate-400">
                {{ t('permissions.sectionRoles', { count: group.roles.length }) }}
              </p>
              <div class="space-y-1">
                <div
                  v-for="role in (group.category === 'deny' ? group.roles : group.roles.slice(0, groupLimitFor(`target-role-${group.category}`)))"
                  :key="role.principal.id || role.principal.name"
                  class="rounded-lg border border-indigo-200/80 bg-indigo-50/40 px-2.5 py-1.5"
                >
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <div class="flex flex-wrap items-center gap-1.5">
                      <span class="font-mono font-semibold text-indigo-950">{{ role.principal.name }}</span>
                      <span class="rounded bg-white px-1.5 py-0.5 text-[10px] font-medium text-indigo-800 ring-1 ring-indigo-200">
                        {{ formatPrincipalType(role.principal.principal_type, t) }}
                      </span>
                    </div>
                    <div class="flex flex-wrap items-center gap-1">
                      <span
                        v-for="p in role.permissions"
                        :key="`${p.state}-${p.name}`"
                        class="rounded px-1.5 py-0.5 font-mono text-[10px] font-bold"
                        :class="stateBadgeClass(p.state)"
                      >
                        {{ p.state }} {{ p.name }}
                      </span>
                    </div>
                  </div>
                  <p v-if="role.roleMeaning" class="mt-1 text-[11px] text-slate-600">
                    {{ role.roleMeaning }}
                  </p>
                </div>
              </div>
              <ExplorerShowMoreButton
                v-if="group.category !== 'deny' && group.roles.length > groupLimitFor(`target-role-${group.category}`)"
                :shown="groupLimitFor(`target-role-${group.category}`)"
                :total="group.roles.length"
                :test-id="`target-group-role-more-${group.category}`"
                @more="showMoreInGroup(`target-role-${group.category}`)"
              />
            </div>
          </div>
        </div>
      </div>

      <!-- Detailed Flat Table View -->
      <div v-else class="space-y-2">
        <div class="max-h-[420px] overflow-auto rounded-lg border border-slate-200">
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
                v-for="entry in tableTargetEntries.rows"
                :key="`${entry.principal.id}|${entry.permission.id}|${entry.via_role ?? ''}`"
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
          :shown="tableTargetEntries.shownTotal"
          :total="filteredTargetEntries.length"
          test-id="permission-results-more"
          @more="limit += PAGE_SIZE"
        />
      </div>
    </div>
  </div>
</template>
