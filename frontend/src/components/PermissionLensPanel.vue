<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { Lock, Search } from 'lucide-vue-next'
import { useI18n } from '../i18n'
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

const { t } = useI18n()

const lensMode = ref<'principal' | 'target'>('principal')

const servers = ref<ServerView[]>([])
const principalServerId = ref('')
const principalQuery = ref('')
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

async function loadServers(): Promise<void> {
  try {
    servers.value = (await api.listServers()) ?? []
    const firstSrv = servers.value[0]
    if (!targetServerId.value && firstSrv) {
      targetServerId.value = firstSrv.id
    }
  } catch {
    servers.value = []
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
  } catch {
    if (seq === databasesSeq) {
      serverDatabases.value = []
    }
  }
}

onMounted(() => {
  void loadServers()
  void loadPrincipals()
})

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
      <Lock class="h-4 w-4 text-tejon-emerald" />
      <h3 class="text-sm font-bold text-tejon-navy">{{ t('permissions.title') }}</h3>
    </div>

    <div class="mt-3 flex gap-1.5">
      <button
        type="button"
        data-testid="lens-tab-principal"
        class="flex-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold"
        :class="lensMode === 'principal' ? 'bg-tejon-navy text-white' : 'bg-slate-100 text-slate-700'"
        @click="lensMode = 'principal'"
      >
        {{ t('permissions.principalTab') }}
      </button>
      <button
        type="button"
        data-testid="lens-tab-target"
        class="flex-1 rounded-lg px-2.5 py-1.5 text-xs font-semibold"
        :class="lensMode === 'target' ? 'bg-tejon-navy text-white' : 'bg-slate-100 text-slate-700'"
        @click="lensMode = 'target'"
      >
        {{ t('permissions.targetTab') }}
      </button>
    </div>

    <div v-if="lensMode === 'principal'" class="mt-3 space-y-2 text-xs">
      <select
        v-model="principalServerId"
        data-testid="principal-server-select"
        :aria-label="t('permissions.principalServerAria')"
        class="w-full rounded border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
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
          class="w-full rounded border border-slate-300 py-1.5 pl-8 pr-2.5 text-xs focus:border-tejon-emerald focus:outline-none"
        />
      </div>

      <div
        data-testid="principal-picker-list"
        class="max-h-40 space-y-1 overflow-y-auto rounded border border-slate-200 bg-slate-50/70 p-1.5"
      >
        <p v-if="principalsLoading" class="px-2 py-1 text-[11px] text-slate-500">
          {{ t('permissions.searchingPrincipals') }}
        </p>
        <p v-else-if="principals.length === 0" class="px-2 py-1 text-[11px] text-slate-500">
          {{ t('permissions.noPrincipals') }}
        </p>
        <button
          v-for="p in principals"
          :key="p.id"
          type="button"
          :data-testid="`principal-option-${p.id}`"
          class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left transition"
          :class="
            selectedPrincipalId === p.id
              ? 'bg-tejon-emerald-dark text-white'
              : 'bg-white text-slate-800 hover:bg-emerald-50'
          "
          @click="selectPrincipal(p)"
        >
          <span class="truncate font-medium">{{ p.name }} · {{ p.principal_type }}</span>
          <span
            v-if="p.is_superuser_or_sysadmin"
            class="shrink-0 rounded px-1.5 py-0.5 text-[10px] font-semibold"
            :class="selectedPrincipalId === p.id ? 'bg-white/20 text-white' : 'bg-amber-100 text-amber-900'"
          >
            {{ t('explorer.adminBadge') }}
          </span>
        </button>
      </div>

      <div v-if="principalAccess" class="space-y-1.5 rounded bg-slate-50 p-2.5">
        <p class="font-bold text-tejon-navy">
          {{ principalAccess.principal.name }} ({{ principalAccess.principal.principal_type }})
        </p>
        <p v-if="principalAccess.inherited_roles.length" class="text-[11px] text-slate-600">
          {{ t('permissions.inheritedRoles', { roles: principalAccess.inherited_roles.map((r) => r.name).join(', ') }) }}
        </p>
        <ul class="space-y-1">
          <li v-for="perm in principalAccess.permissions" :key="perm.id" class="font-mono text-[11px]">
            {{ perm.state }} {{ perm.permission_name }} → {{ perm.object_name || perm.scope_type }}
          </li>
        </ul>
      </div>
    </div>

    <div v-else class="mt-3 space-y-2 text-xs">
      <select
        v-model="targetServerId"
        data-testid="target-server-select"
        :aria-label="t('permissions.targetServerAria')"
        class="w-full rounded border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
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
        class="w-full rounded border border-slate-300 bg-white px-2.5 py-1.5 text-xs"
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
        class="w-full rounded border border-slate-300 px-2.5 py-1.5 text-xs"
      />
      <button
        type="button"
        data-testid="query-target-access-btn"
        :disabled="lensLoading"
        class="w-full rounded bg-tejon-emerald-dark px-3 py-1.5 font-semibold text-white hover:bg-[#07663E] disabled:opacity-50"
        @click="runTargetQuery"
      >
        {{ t('permissions.queryTargetBtn') }}
      </button>
      <div v-if="targetAccess" class="space-y-1 rounded bg-slate-50 p-2.5">
        <p v-if="targetAccess.entries.length === 0" class="text-slate-500">{{ t('permissions.noRecordedPerms') }}</p>
        <div
          v-for="(entry, idx) in targetAccess.entries"
          :key="idx"
          class="flex items-center justify-between border-b border-slate-200 py-1 last:border-0"
        >
          <span class="font-semibold text-tejon-navy">{{ entry.principal.name }}</span>
          <span class="text-[11px] text-slate-600">
            {{ entry.permission.state }} {{ entry.permission.permission_name }}
            <em v-if="entry.via_role" class="text-indigo-700"> {{ t('permissions.viaRole', { role: entry.via_role }) }}</em>
          </span>
        </div>
      </div>
    </div>

    <p v-if="lensError" class="mt-2 text-xs text-red-700">{{ lensError }}</p>
  </div>
</template>
