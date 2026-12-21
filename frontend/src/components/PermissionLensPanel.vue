<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { CheckCircle2, Eye, Lock, Search } from 'lucide-vue-next'
import ExplorerShowMoreButton from './ExplorerShowMoreButton.vue'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import { isSystemPrincipalName } from '../utils/graphLayout'
import { formatPrincipalType } from '../utils/principals'
import { isRolePrincipalType } from '../utils/permissionGroups'
import { describeRoleMeaning } from '../utils/roleDescriptions'
import {
  api,
  getApi,
  type DatabaseRecord,
  type PrincipalAccessView,
  type PrincipalRecord,
  type ServerView,
  type TargetAccessView,
} from '../types/api'

const props = defineProps<{
  defaultServerId?: string
  defaultDbName?: string
  defaultObjectName?: string
}>()

const emit = defineEmits<{
  (e: 'principal-access', res: PrincipalAccessView): void
  (e: 'target-access', res: TargetAccessView): void
}>()

const { t } = useI18n()
const serversStore = useServersStore()

const lensMode = ref<'principal' | 'target'>('principal')

const servers = ref<ServerView[]>([])
const principalServerId = ref('')
const principalQuery = ref('')
const hideSystemPrincipals = ref(true)
const kindFilter = ref<'all' | 'accounts' | 'roles'>('all')
const principals = ref<PrincipalRecord[]>([])
const principalsLoading = ref(false)
const selectedPrincipalId = ref('')

const targetServerId = ref('')
const targetDbName = ref('')
const targetObjectName = ref('')
const serverDatabases = ref<DatabaseRecord[]>([])

const principalAccess = ref<PrincipalAccessView | null>(null)
const targetAccess = ref<TargetAccessView | null>(null)
const lensLoading = ref(false)
const lensError = ref<string | null>(null)

let principalsSeq = 0
let databasesSeq = 0
let principalQuerySeq = 0
let targetQuerySeq = 0

const serverEngineById = computed(() => {
  const map = new Map<string, string>()
  for (const s of servers.value) map.set(s.id, s.engine)
  return map
})

function roleMeaningFor(p: PrincipalRecord): string | null {
  return describeRoleMeaning(p.name, t, serverEngineById.value.get(p.server_id), p.database_id ? 'database' : 'server')
}

const serverNameById = computed(() => {
  const m = new Map<string, string>()
  for (const s of servers.value) m.set(s.id, s.name)
  return m
})

const systemPrincipalsCount = computed(
  () => principals.value.filter((p) => isSystemPrincipalName(p.name)).length
)

const visiblePrincipals = computed(() => {
  if (principalQuery.value.trim().length > 0 || !hideSystemPrincipals.value) {
    return principals.value
  }
  return principals.value.filter((p) => !isSystemPrincipalName(p.name))
})

const visibleAccountPrincipals = computed(() =>
  visiblePrincipals.value.filter((p) => !isRolePrincipalType(p.principal_type))
)

const visibleRolePrincipals = computed(() =>
  visiblePrincipals.value.filter((p) => isRolePrincipalType(p.principal_type))
)

const displayedSections = computed<Array<{ kind: 'accounts' | 'roles'; items: PrincipalRecord[] }>>(() => {
  const out: Array<{ kind: 'accounts' | 'roles'; items: PrincipalRecord[] }> = []
  if ((kindFilter.value === 'all' || kindFilter.value === 'accounts') && visibleAccountPrincipals.value.length > 0) {
    out.push({ kind: 'accounts', items: visibleAccountPrincipals.value })
  }
  if ((kindFilter.value === 'all' || kindFilter.value === 'roles') && visibleRolePrincipals.value.length > 0) {
    out.push({ kind: 'roles', items: visibleRolePrincipals.value })
  }
  return out
})

const PAGE_SIZE = 200
const sectionLimits = ref<Record<'accounts' | 'roles', number>>({
  accounts: PAGE_SIZE,
  roles: PAGE_SIZE,
})

function showMoreSection(kind: 'accounts' | 'roles'): void {
  sectionLimits.value = {
    ...sectionLimits.value,
    [kind]: sectionLimits.value[kind] + PAGE_SIZE,
  }
}

watch([principals, principalQuery, hideSystemPrincipals, kindFilter], () => {
  sectionLimits.value = { accounts: PAGE_SIZE, roles: PAGE_SIZE }
})

interface PaginatedPrincipalRow {
  principal: PrincipalRecord
  typeLabel: string
  serverName: string
  roleMeaning: string | null
}

const paginatedSections = computed<
  Array<{ kind: 'accounts' | 'roles'; total: number; limit: number; rows: PaginatedPrincipalRow[] }>
>(() =>
  displayedSections.value.map((sec) => {
    const limit = sectionLimits.value[sec.kind]
    const slice = sec.items.slice(0, limit)
    return {
      kind: sec.kind,
      total: sec.items.length,
      limit,
      rows: slice.map((p) => ({
        principal: p,
        typeLabel: formatPrincipalType(p.principal_type, t),
        serverName: serverNameById.value.get(p.server_id) ?? '',
        roleMeaning: sec.kind === 'roles' ? roleMeaningFor(p) : null,
      })),
    }
  })
)

const displayedPrincipalCount = computed(() =>
  displayedSections.value.reduce((sum, sec) => sum + sec.items.length, 0)
)
const principalsCapped = computed(() => principals.value.length >= 100)

const targetServerOptions = computed<Array<{ id: string; name: string }>>(() => {
  const opts = servers.value.map((s) => ({ id: s.id, name: s.name }))
  const current = targetServerId.value.trim()
  if (current && !opts.some((o) => o.id === current)) {
    opts.unshift({ id: current, name: current })
  }
  return opts
})

const targetDatabaseOptions = computed<Array<{ id: string; name: string }>>(() => {
  const opts = serverDatabases.value.map((d) => ({ id: d.id, name: d.name }))
  const current = targetDbName.value.trim()
  if (current && !opts.some((o) => o.name === current)) {
    opts.unshift({ id: `prop-${current}`, name: current })
  }
  return opts
})

let serversSeq = 0

async function loadServers(): Promise<void> {
  const seq = ++serversSeq
  try {
    const list = (await api.listServers()) ?? []
    if (seq !== serversSeq) return
    servers.value = list
    const firstSrv = servers.value[0]
    if (!targetServerId.value && firstSrv) {
      targetServerId.value = firstSrv.id
    }
  } catch (err) {
    if (seq !== serversSeq) return
    servers.value = []
    lensError.value = err instanceof Error ? err.message : String(err)
  }
}

async function loadPrincipals(): Promise<void> {
  const fn = getApi().listPrincipals
  if (typeof fn !== 'function') return
  const seq = ++principalsSeq
  principalsLoading.value = true
  try {
    const list = (await fn(principalServerId.value, principalQuery.value)) ?? []
    if (seq !== principalsSeq) return
    principals.value = list
  } catch (err) {
    if (seq !== principalsSeq) return
    lensError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (seq === principalsSeq) {
      principalsLoading.value = false
    }
  }
}

async function loadServerDatabases(srvId: string): Promise<void> {
  const fn = getApi().listServerDatabases
  if (typeof fn !== 'function' || !srvId.trim()) {
    serverDatabases.value = []
    return
  }
  const seq = ++databasesSeq
  try {
    const list = (await fn(srvId.trim())) ?? []
    if (seq !== databasesSeq) return
    serverDatabases.value = list
  } catch (err) {
    if (seq === databasesSeq) {
      serverDatabases.value = []
      lensError.value = err instanceof Error ? err.message : String(err)
    }
  }
}

onMounted(() => {
  void loadServers()
  void loadPrincipals()
})

watch(
  () => serversStore.catalogVersion,
  () => {
    void loadServers()
    void loadPrincipals()
    if (targetServerId.value) {
      void loadServerDatabases(targetServerId.value)
    }
    if (selectedPrincipalId.value && principalAccess.value) {
      void runPrincipalQuery(selectedPrincipalId.value)
    }
    if (targetAccess.value) {
      void runTargetQuery()
    }
  }
)

watch(
  () => [props.defaultServerId, props.defaultDbName, props.defaultObjectName] as const,
  ([srvId, dbName, objName]) => {
    if (srvId !== undefined) targetServerId.value = srvId
    if (dbName !== undefined) targetDbName.value = dbName
    if (objName !== undefined) targetObjectName.value = objName
  },
  { immediate: true }
)

watch(
  targetServerId,
  (srvId) => {
    void loadServerDatabases(srvId)
  },
  { immediate: true }
)

watch([principalServerId, principalQuery], () => {
  void loadPrincipals()
})

async function selectPrincipal(principal: PrincipalRecord): Promise<void> {
  selectedPrincipalId.value = principal.id
  await runPrincipalQuery(principal.id)
}

async function runPrincipalQuery(principalID = selectedPrincipalId.value): Promise<void> {
  if (!principalID.trim()) return
  const seq = ++principalQuerySeq
  lensLoading.value = true
  lensError.value = null
  try {
    const res = await api.queryPrincipalAccess(principalID.trim())
    if (seq !== principalQuerySeq) return
    principalAccess.value = res
    emit('principal-access', res)
  } catch (err) {
    if (seq === principalQuerySeq) {
      lensError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === principalQuerySeq) {
      lensLoading.value = false
    }
  }
}

async function runTargetQuery(): Promise<void> {
  const seq = ++targetQuerySeq
  lensLoading.value = true
  lensError.value = null
  try {
    const res = await api.queryTargetAccess(
      targetServerId.value.trim(),
      targetDbName.value.trim(),
      targetObjectName.value.trim()
    )
    if (seq !== targetQuerySeq) return
    targetAccess.value = res
    emit('target-access', res)
  } catch (err) {
    if (seq === targetQuerySeq) {
      lensError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (seq === targetQuerySeq) {
      lensLoading.value = false
    }
  }
}
</script>

<template>
  <div class="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
    <div class="flex items-center gap-2 border-b border-slate-200 pb-2">
      <Lock class="h-4 w-4 shrink-0 text-tejon-emerald" />
      <h3 class="text-sm font-bold text-tejon-navy">{{ t('permissions.title') }}</h3>
    </div>

    <div class="mt-3 flex gap-1.5">
      <button
        type="button"
        data-testid="lens-tab-principal"
        class="flex-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition"
        :class="lensMode === 'principal' ? 'bg-tejon-navy text-white' : 'bg-slate-100 text-slate-700 hover:bg-slate-200'"
        @click="lensMode = 'principal'"
      >
        {{ t('permissions.principalTab') }}
      </button>
      <button
        type="button"
        data-testid="lens-tab-target"
        class="flex-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition"
        :class="lensMode === 'target' ? 'bg-tejon-navy text-white' : 'bg-slate-100 text-slate-700 hover:bg-slate-200'"
        @click="lensMode = 'target'"
      >
        {{ t('permissions.targetTab') }}
      </button>
    </div>

    <div v-if="lensMode === 'principal'" class="mt-3 space-y-2.5 text-xs">
      <p class="text-[11px] text-slate-500">{{ t('permissions.principalHint') }}</p>

      <select
        v-model="principalServerId"
        data-testid="principal-server-select"
        :aria-label="t('permissions.principalServerAria')"
        class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
      >
        <option value="">{{ t('permissions.allServers') }}</option>
        <option v-for="srv in servers" :key="srv.id" :value="srv.id">
          {{ srv.name }}
        </option>
      </select>

      <div class="relative">
        <Search class="pointer-events-none absolute left-2.5 top-2 h-3.5 w-3.5 text-slate-400" />
        <input
          v-model="principalQuery"
          type="text"
          data-testid="principal-search-input"
          :placeholder="t('permissions.searchPlaceholder')"
          class="w-full rounded-lg border border-slate-300 py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
        />
      </div>

      <div v-if="visiblePrincipals.length > 0" class="flex flex-wrap items-center gap-1" role="group">
        <button
          type="button"
          data-testid="lens-kind-all"
          :aria-pressed="kindFilter === 'all'"
          class="rounded-full border px-2 py-0.5 text-[10px] font-semibold transition"
          :class="
            kindFilter === 'all'
              ? 'border-tejon-navy bg-tejon-navy text-white'
              : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-100'
          "
          @click="kindFilter = 'all'"
        >
          {{ t('permissions.kindAll', { count: visiblePrincipals.length }) }}
        </button>
        <button
          type="button"
          data-testid="lens-kind-accounts"
          :aria-pressed="kindFilter === 'accounts'"
          class="rounded-full border px-2 py-0.5 text-[10px] font-semibold transition"
          :class="
            kindFilter === 'accounts'
              ? 'border-tejon-navy bg-tejon-navy text-white'
              : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-100'
          "
          @click="kindFilter = 'accounts'"
        >
          {{ t('permissions.kindAccounts', { count: visibleAccountPrincipals.length }) }}
        </button>
        <button
          type="button"
          data-testid="lens-kind-roles"
          :aria-pressed="kindFilter === 'roles'"
          class="rounded-full border px-2 py-0.5 text-[10px] font-semibold transition"
          :class="
            kindFilter === 'roles'
              ? 'border-tejon-navy bg-tejon-navy text-white'
              : 'border-slate-300 bg-white text-slate-600 hover:bg-slate-100'
          "
          @click="kindFilter = 'roles'"
        >
          {{ t('permissions.kindRoles', { count: visibleRolePrincipals.length }) }}
        </button>
      </div>

      <label
        v-if="systemPrincipalsCount > 0 && !principalQuery.trim()"
        class="flex cursor-pointer items-center gap-2 text-[11px] text-slate-600 select-none"
      >
        <input
          v-model="hideSystemPrincipals"
          type="checkbox"
          data-testid="lens-hide-system-toggle"
          class="h-3.5 w-3.5 rounded border-slate-300 text-tejon-emerald-dark focus:ring-tejon-emerald"
        />
        <span>{{ t('permissions.hideSystemPrincipals', { count: systemPrincipalsCount }) }}</span>
      </label>

      <p
        v-if="principalsCapped"
        data-testid="lens-principals-capped-banner"
        class="rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-900"
      >
        {{ t('permissions.principalsCappedWarning') }}
      </p>

      <div
        data-testid="principal-picker-list"
        class="max-h-64 space-y-2 overflow-y-auto rounded-lg border border-slate-200 bg-slate-50/70 p-1.5"
      >
        <p v-if="principalsLoading" class="px-2 py-2 text-[11px] text-slate-500">
          {{ t('permissions.searchingPrincipals') }}
        </p>
        <p v-else-if="principals.length === 0" class="px-2 py-2 text-[11px] text-slate-500">
          {{ t('permissions.noPrincipals') }}
        </p>
        <div
          v-else-if="visiblePrincipals.length === 0"
          class="space-y-2 px-2 py-2 text-[11px] text-slate-600"
        >
          <p>{{ t('permissions.onlySystemPrincipalsHint', { count: systemPrincipalsCount }) }}</p>
          <button
            type="button"
            data-testid="lens-show-system-btn"
            class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-1 text-[11px] font-semibold text-tejon-navy hover:bg-slate-50"
            @click="hideSystemPrincipals = false"
          >
            <Eye class="h-3 w-3" />
            {{ t('permissions.showSystemBtn') }}
          </button>
        </div>
        <p v-else-if="displayedPrincipalCount === 0" class="px-2 py-2 text-[11px] text-slate-500">
          {{ t('permissions.noPrincipals') }}
        </p>
        <div v-else v-for="section in paginatedSections" :key="section.kind" class="space-y-1">
          <p
            v-if="kindFilter === 'all'"
            class="px-1.5 pt-0.5 text-[10px] font-bold uppercase tracking-wide text-slate-400"
          >
            {{
              section.kind === 'roles'
                ? t('permissions.sectionRoles', { count: section.total })
                : t('permissions.sectionAccounts', { count: section.total })
            }}
          </p>
          <button
            v-for="row in section.rows"
            :key="row.principal.id"
            type="button"
            :data-testid="`principal-option-${row.principal.id}`"
            class="w-full rounded-lg border px-2.5 py-2 text-left transition"
            :class="
              selectedPrincipalId === row.principal.id
                ? 'border-tejon-emerald-dark bg-tejon-emerald-dark text-white'
                : 'border-slate-200 bg-white text-slate-800 hover:border-tejon-emerald hover:bg-emerald-50/40'
            "
            @click="selectPrincipal(row.principal)"
          >
            <span class="block truncate font-semibold" :title="row.principal.name">{{ row.principal.name }}</span>
            <div class="mt-1 flex flex-wrap items-center gap-1 text-[10px]">
              <span
                class="rounded px-1.5 py-0.5 font-medium"
                :class="
                  selectedPrincipalId === row.principal.id
                    ? 'bg-white/20 text-white'
                    : 'bg-slate-100 text-slate-700'
                "
              >
                {{ row.typeLabel }}
              </span>
              <span
                v-if="row.principal.is_superuser_or_sysadmin"
                class="rounded px-1.5 py-0.5 font-semibold"
                :class="selectedPrincipalId === row.principal.id ? 'bg-amber-300/30 text-white' : 'bg-amber-100 text-amber-900'"
              >
                {{ t('explorer.adminBadge') }}
              </span>
              <span
                v-if="row.principal.is_disabled"
                class="rounded px-1.5 py-0.5 font-medium"
                :class="selectedPrincipalId === row.principal.id ? 'bg-rose-300/30 text-white' : 'bg-rose-100 text-rose-800'"
              >
                {{ t('permissions.disabledBadge') }}
              </span>
              <span
                v-if="!principalServerId && row.serverName"
                class="truncate"
                :class="selectedPrincipalId === row.principal.id ? 'text-white/80' : 'text-slate-500'"
              >
                · {{ row.serverName }}
              </span>
            </div>
            <p
              v-if="row.roleMeaning"
              class="mt-1 text-[10px] leading-snug"
              :class="selectedPrincipalId === row.principal.id ? 'text-white/85' : 'text-slate-500'"
            >
              {{ row.roleMeaning }}
            </p>
          </button>
          <ExplorerShowMoreButton
            v-if="section.total > section.limit"
            :shown="section.limit"
            :total="section.total"
            :test-id="`lens-more-${section.kind}`"
            @more="showMoreSection(section.kind)"
          />
        </div>
      </div>

      <div
        v-if="principalAccess"
        class="flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-2 text-[11px] font-medium text-emerald-900"
      >
        <CheckCircle2 class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" />
        <span class="min-w-0 truncate">
          {{ t('permissions.showingInPanel', { count: principalAccess.permissions.length, name: principalAccess.principal.name }) }}
        </span>
      </div>
    </div>

    <div v-else class="mt-3 space-y-2.5 text-xs">
      <p class="text-[11px] text-slate-500">{{ t('permissions.targetHint') }}</p>

      <select
        v-model="targetServerId"
        data-testid="target-server-select"
        :aria-label="t('permissions.targetServerAria')"
        class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
      >
        <option value="">{{ t('permissions.selectServer') }}</option>
        <option v-for="srv in targetServerOptions" :key="srv.id" :value="srv.id">
          {{ srv.name }}
        </option>
      </select>

      <select
        v-model="targetDbName"
        data-testid="target-db-select"
        :aria-label="t('permissions.targetDbAria')"
        class="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
      >
        <option value="">{{ t('permissions.allDatabases') }}</option>
        <option v-for="db in targetDatabaseOptions" :key="db.id" :value="db.name">
          {{ db.name }}
        </option>
      </select>

      <input
        v-model="targetObjectName"
        data-testid="target-object-input"
        :placeholder="t('permissions.targetObjectPlaceholder')"
        class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
      />
      <button
        type="button"
        data-testid="query-target-access-btn"
        :disabled="lensLoading"
        class="w-full rounded-lg bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        @click="runTargetQuery"
      >
        {{ t('permissions.queryTargetBtn') }}
      </button>

      <div
        v-if="targetAccess"
        class="flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-2 text-[11px] font-medium text-emerald-900"
      >
        <CheckCircle2 class="h-3.5 w-3.5 shrink-0 text-tejon-emerald-dark" />
        <span class="min-w-0 truncate">
          {{ t('permissions.showingTargetInPanel', { count: targetAccess.entries.length }) }}
        </span>
      </div>
    </div>

    <p v-if="lensError" role="alert" data-testid="permission-lens-error" class="mt-2 text-xs text-red-700">{{ lensError }}</p>
  </div>
</template>
