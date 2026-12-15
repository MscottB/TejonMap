<script setup lang="ts">
import { computed, onMounted, reactive, ref, shallowRef, watch, type Ref } from 'vue'
import {
  AlertTriangle,
  Check,
  Code2,
  Copy,
  Database,
  Download,
  RefreshCw,
  Search,
  ShieldAlert,
  ShieldCheck,
  Trash2,
  UserCheck,
  Users,
} from 'lucide-vue-next'
import AccessByObjectPanel from '../components/AccessByObjectPanel.vue'
import { useI18n } from '../i18n'
import { useServersStore } from '../stores/servers'
import { formatPrincipalType } from '../utils/principals'
import { buildAccessGovernanceCSV, buildAccessGovernanceMarkdown } from '../utils/accessExport'
import {
  api,
  type AccessAccountSummary,
  type AccessGovernanceReport,
  type PrincipalAccessDetail,
} from '../types/api'

type KpiFilter = 'all' | 'admin' | 'write' | 'execute' | 'read' | 'undocumented' | 'disabled'
type DetailTab = 'custody' | 'routines' | 'objects'
type TypeFilter = 'all' | 'login' | 'user' | 'role'
type ObjectMode = 'all' | 'write' | 'deny'
type SortKey = 'level' | 'name' | 'permissions' | 'sessions'
// Render caps: a server can expose thousands of principals and a role like PUBLIC thousands of grants.
const ACCOUNT_PAGE = 200
const DETAIL_PAGE = 100
const ROLE_SUGGESTIONS = 50
const FILTER_DEBOUNCE_MS = 200

const { t } = useI18n()
const serversStore = useServersStore()

const selectedServerId = ref('')
// 'objects' answers the reverse question: who can reach a given table, view or routine.
const viewMode = ref<'accounts' | 'objects'>('accounts')
const selectedDbName = ref('')
const searchQuery = ref('')
const hideSystem = ref(true)
const kpiFilter = ref<KpiFilter>('all')
const typeFilter = ref<TypeFilter>('all')
const roleFilter = ref('')
const sessionsOnly = ref(false)
const sortKey = ref<SortKey>('level')
const accountLimit = ref(ACCOUNT_PAGE)

const loadingReport = ref(false)
const reportError = ref<string | null>(null)
// Shallow: the report is only ever replaced whole, and deep proxies over tens of thousands of accounts slow every filter pass.
const report = shallowRef<AccessGovernanceReport | null>(null)

const selectedPrincipalId = ref('')
const loadingDetail = ref(false)
const detailError = ref<string | null>(null)
const detail = ref<PrincipalAccessDetail | null>(null)
const activeDetailTab = ref<DetailTab>('objects')
const routineFilter = ref('')
const objectFilter = ref('')
const objectMode = ref<ObjectMode>('all')
const routineLimit = ref(DETAIL_PAGE)
const objectLimit = ref(DETAIL_PAGE)

const savingCustody = ref(false)
const custodyMessage = ref<string | null>(null)
const custodyError = ref<string | null>(null)
const copiedSqlKey = ref<string | null>(null)
const exportNotice = ref<string | null>(null)

const custodyForm = reactive({
  assigned_to: '',
  owner_area: '',
  ticket_ref: '',
  granted_at: '',
  purpose: '',
  notes: '',
})

let reportSeq = 0
let detailSeq = 0

function syncFormFromAccount(acc: AccessAccountSummary | null): void {
  custodyForm.assigned_to = acc?.custody?.assigned_to ?? ''
  custodyForm.owner_area = acc?.custody?.owner_area ?? ''
  custodyForm.ticket_ref = acc?.custody?.ticket_ref ?? ''
  custodyForm.granted_at = acc?.custody?.granted_at ?? ''
  custodyForm.purpose = acc?.custody?.purpose ?? ''
  custodyForm.notes = acc?.custody?.notes ?? ''
  custodyMessage.value = null
  custodyError.value = null
}

async function loadReport(): Promise<void> {
  const srvId = selectedServerId.value.trim()
  if (!srvId) {
    report.value = null
    detail.value = null
    selectedPrincipalId.value = ''
    return
  }
  const seq = ++reportSeq
  loadingReport.value = true
  reportError.value = null
  exportNotice.value = null
  try {
    const res = await api.getServerAccessGovernance(srvId)
    if (seq !== reportSeq) return
    report.value = res
    if (selectedDbName.value && !res.databases.some((d) => d.name === selectedDbName.value)) {
      selectedDbName.value = ''
    }
    const stillExists = res.accounts.some((a) => a.principal.id === selectedPrincipalId.value)
    if (stillExists && selectedPrincipalId.value) {
      await loadDetail(selectedPrincipalId.value)
    } else {
      const firstVisible = res.accounts.find((a) => !a.is_system) ?? res.accounts[0] ?? null
      if (firstVisible) {
        await selectAccount(firstVisible)
      } else {
        selectedPrincipalId.value = ''
        detail.value = null
        syncFormFromAccount(null)
      }
    }
  } catch (err) {
    if (seq !== reportSeq) return
    reportError.value = err instanceof Error ? err.message : String(err)
    report.value = null
  } finally {
    if (seq === reportSeq) loadingReport.value = false
  }
}

async function loadDetail(principalID: string): Promise<void> {
  const srvId = selectedServerId.value.trim()
  if (!srvId || !principalID) {
    detail.value = null
    return
  }
  const seq = ++detailSeq
  loadingDetail.value = true
  detailError.value = null
  try {
    const res = await api.getPrincipalAccessDetail(srvId, principalID)
    if (seq !== detailSeq) return
    detail.value = res
    syncFormFromAccount(res.account)
  } catch (err) {
    if (seq !== detailSeq) return
    detailError.value = err instanceof Error ? err.message : String(err)
    detail.value = null
  } finally {
    if (seq === detailSeq) loadingDetail.value = false
  }
}

async function selectAccount(acc: AccessAccountSummary): Promise<void> {
  selectedPrincipalId.value = acc.principal.id
  routineFilter.value = ''
  objectFilter.value = ''
  objectMode.value = 'all'
  routineLimit.value = DETAIL_PAGE
  objectLimit.value = DETAIL_PAGE
  syncFormFromAccount(acc)
  await loadDetail(acc.principal.id)
}

// SQL Server logins / Windows groups and PostgreSQL LOGIN_ROLE sign in; *_ROLE only groups permissions.
function principalKind(type: string): Exclude<TypeFilter, 'all'> {
  const up = type.toUpperCase()
  if (up.includes('LOGIN') || up === 'WINDOWS_GROUP') return 'login'
  return up.includes('ROLE') ? 'role' : 'user'
}

// Typed filters wait for a pause before walking every account of the server; emptying one applies at once.
function debouncedNeedle(source: Ref<string>): Ref<string> {
  const needle = ref('')
  let timer: number | undefined
  watch(source, (raw) => {
    window.clearTimeout(timer)
    const next = raw.trim().toLowerCase()
    if (!next) {
      needle.value = ''
      return
    }
    timer = window.setTimeout(() => {
      needle.value = next
    }, FILTER_DEBOUNCE_MS)
  })
  return needle
}

const searchNeedle = debouncedNeedle(searchQuery)
const roleNeedle = debouncedNeedle(roleFilter)

// Search text per account, built on first use and kept until that account object is replaced (reload or custody save).
const haystacks = new WeakMap<AccessAccountSummary, string>()
function haystackOf(acc: AccessAccountSummary): string {
  let hay = haystacks.get(acc)
  if (hay === undefined) {
    hay = [
      acc.principal.name,
      acc.principal.principal_type,
      acc.database_name,
      acc.access_level,
      acc.custody?.assigned_to ?? '',
      acc.custody?.owner_area ?? '',
      acc.custody?.ticket_ref ?? '',
      acc.custody?.purpose ?? '',
      acc.custody?.notes ?? '',
      acc.inherited_roles.join(' '),
      acc.databases.join(' '),
      acc.observed_apps.join(' '),
    ]
      .join(' ')
      .toLowerCase()
    haystacks.set(acc, hay)
  }
  return hay
}

const nameCollator = new Intl.Collator(undefined, { sensitivity: 'base', numeric: true })

const roleNames = computed<string[]>(() => {
  const names = new Set<string>()
  for (const acc of report.value?.accounts ?? []) {
    for (const role of acc.inherited_roles) names.add(role)
  }
  return [...names].sort(nameCollator.compare)
})

// The datalist is re-rendered with the view, so it only carries the closest matches instead of every role.
const roleSuggestions = computed<string[]>(() => {
  const q = roleFilter.value.trim().toLowerCase()
  const out: string[] = []
  for (const name of roleNames.value) {
    if (!name.toLowerCase().includes(q)) continue
    out.push(name)
    if (out.length === ROLE_SUGGESTIONS) break
  }
  return out
})

const matchingAccounts = computed<AccessAccountSummary[]>(() => {
  const list = report.value?.accounts ?? []
  const dbNeedle = selectedDbName.value.trim().toLowerCase()
  const q = searchNeedle.value
  const roleNeedleValue = roleNeedle.value
  // A full role name selects exactly that role; partial text narrows by any role containing it.
  const roleExact = Boolean(roleNeedleValue) && roleNames.value.some((r) => r.toLowerCase() === roleNeedleValue)

  return list.filter((acc) => {
    if (hideSystem.value && acc.is_system && !q) return false
    if (typeFilter.value !== 'all' && principalKind(acc.principal.principal_type) !== typeFilter.value) return false
    if (sessionsOnly.value && acc.active_session_count <= 0) return false
    if (
      roleNeedleValue &&
      !acc.inherited_roles.some((r) => {
        const role = r.toLowerCase()
        return roleExact ? role === roleNeedleValue : role.includes(roleNeedleValue)
      })
    ) {
      return false
    }

    if (dbNeedle) {
      const matchesOwnDB = (acc.database_name || '').toLowerCase() === dbNeedle
      const matchesAccessDB = acc.databases.some((d) => d.toLowerCase() === dbNeedle)
      if (!matchesOwnDB && !matchesAccessDB) return false
    }

    switch (kpiFilter.value) {
      case 'admin':
        if (acc.access_level !== 'admin') return false
        break
      case 'write':
        if (acc.access_level !== 'write') return false
        break
      case 'execute':
        if (acc.access_level !== 'execute' && acc.routine_count === 0) return false
        break
      case 'read':
        if (acc.access_level !== 'read') return false
        break
      case 'undocumented':
        if (acc.custody?.assigned_to?.trim()) return false
        break
      case 'disabled':
        if (!acc.principal.is_disabled) return false
        break
    }

    return !q || haystackOf(acc).includes(q)
  })
})

// Sorting copies the list (the filter result is cached) and is stable, so ties keep the server order.
const filteredAccounts = computed<AccessAccountSummary[]>(() => {
  const list = matchingAccounts.value
  switch (sortKey.value) {
    case 'name':
      return [...list].sort((a, b) => nameCollator.compare(a.principal.name, b.principal.name))
    case 'permissions':
      return [...list].sort((a, b) => b.permission_count - a.permission_count)
    case 'sessions':
      return [...list].sort((a, b) => b.active_session_count - a.active_session_count)
    default:
      return list
  }
})

const hasActiveFilters = computed(() =>
  Boolean(
    searchQuery.value ||
      roleFilter.value ||
      selectedDbName.value ||
      sessionsOnly.value ||
      kpiFilter.value !== 'all' ||
      typeFilter.value !== 'all'
  )
)

function clearFilters(): void {
  searchQuery.value = ''
  roleFilter.value = ''
  selectedDbName.value = ''
  sessionsOnly.value = false
  kpiFilter.value = 'all'
  typeFilter.value = 'all'
}

const visibleAccounts = computed(() => filteredAccounts.value.slice(0, accountLimit.value))

const filteredRoutines = computed(() => {
  const list = detail.value?.routines ?? []
  const q = routineFilter.value.trim().toLowerCase()
  const dbNeedle = selectedDbName.value.trim().toLowerCase()
  return list.filter((r) => {
    if (dbNeedle && r.database_name.toLowerCase() !== dbNeedle) return false
    if (!q) return true
    return `${r.database_name} ${r.schema_name}.${r.routine_name} ${r.routine_type} ${r.permission_name} ${r.via_role ?? ''} ${r.association_kind}`
      .toLowerCase()
      .includes(q)
  })
})

const filteredObjects = computed(() => {
  const list = detail.value?.objects ?? []
  const q = objectFilter.value.trim().toLowerCase()
  const dbNeedle = selectedDbName.value.trim().toLowerCase()
  return list.filter((o) => {
    if (dbNeedle && o.database_name && o.database_name.toLowerCase() !== dbNeedle) return false
    if (!q) return true
    return `${o.database_name} ${o.object_name} ${o.object_type} ${o.permission_name} ${o.state} ${o.via_role ?? ''}`
      .toLowerCase()
      .includes(q)
  })
})

interface ObjectGroup {
  key: string
  database_name: string
  object_name: string
  object_type: string
  scope_type: string
  via_role: string
  hasWrite: boolean
  hasDeny: boolean
  perms: { name: string; deny: boolean; write: boolean }[]
}

// One row per object with its permissions as chips, instead of one row per permission.
const objectGroups = computed<ObjectGroup[]>(() => {
  const groups = new Map<string, ObjectGroup>()
  for (const o of filteredObjects.value) {
    const key = `${o.database_id}|${o.scope_type}|${o.object_name}|${o.via_role ?? ''}`
    let g = groups.get(key)
    if (!g) {
      g = {
        key,
        database_name: o.database_name,
        object_name: o.object_name,
        object_type: o.object_type,
        scope_type: o.scope_type,
        via_role: o.via_role ?? '',
        hasWrite: false,
        hasDeny: false,
        perms: [],
      }
      groups.set(key, g)
    }
    const deny = o.state === 'DENY'
    g.perms.push({ name: o.permission_name, deny, write: o.is_write && !deny })
    if (deny) g.hasDeny = true
    else if (o.is_write) g.hasWrite = true
  }
  return [...groups.values()]
})

const shownObjectGroups = computed(() =>
  objectGroups.value.filter((g) =>
    objectMode.value === 'write' ? g.hasWrite : objectMode.value === 'deny' ? g.hasDeny : true
  )
)

// Admins and members of fixed roles reach data without explicit grants, so empty lists need explaining.
const accessNotice = computed<string | null>(() => {
  const d = detail.value
  if (!d) return null
  if (d.account.principal.name.toLowerCase() === 'public') return t('access.publicNotice')
  if (d.account.access_level === 'admin') return t('access.implicitAdmin')
  if (d.account.access_level !== 'none' && d.objects.length === 0 && d.routines.length === 0) {
    return t('access.implicitRoles', { roles: d.account.inherited_roles.join(', ') || '—' })
  }
  return null
})

async function handleSaveCustody(clearAll = false): Promise<void> {
  const activeAcc = detail.value?.account
  if (!activeAcc || !report.value) return
  savingCustody.value = true
  custodyMessage.value = null
  custodyError.value = null
  try {
    const saved = await api.savePrincipalCustody({
      server_id: report.value.server_id,
      database_name: activeAcc.database_name,
      principal_name: activeAcc.principal.name,
      assigned_to: clearAll ? '' : custodyForm.assigned_to,
      owner_area: clearAll ? '' : custodyForm.owner_area,
      ticket_ref: clearAll ? '' : custodyForm.ticket_ref,
      granted_at: clearAll ? '' : custodyForm.granted_at,
      purpose: clearAll ? '' : custodyForm.purpose,
      notes: clearAll ? '' : custodyForm.notes,
    })
    const hasData = Boolean(
      saved.assigned_to || saved.owner_area || saved.ticket_ref || saved.granted_at || saved.purpose || saved.notes
    )
    const nextCustody = hasData ? saved : null
    if (detail.value) {
      detail.value = {
        ...detail.value,
        account: { ...detail.value.account, custody: nextCustody },
      }
    }
    if (report.value) {
      const updatedAccounts = report.value.accounts.map((acc) =>
        acc.custody_key === activeAcc.custody_key ? { ...acc, custody: nextCustody } : acc
      )
      const nonSys = updatedAccounts.filter((a) => !a.is_system)
      const documented = nonSys.filter((a) => Boolean(a.custody?.assigned_to?.trim())).length
      report.value = {
        ...report.value,
        accounts: updatedAccounts,
        summary: {
          ...report.value.summary,
          documented_accounts: documented,
          undocumented_accounts: nonSys.length - documented,
        },
      }
    }
    syncFormFromAccount(detail.value?.account ?? null)
    custodyMessage.value = clearAll ? t('access.custodyCleared') : t('access.custodySaved')
  } catch (err) {
    custodyError.value = err instanceof Error ? err.message : String(err)
  } finally {
    savingCustody.value = false
  }
}

async function copySql(key: string, sql: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(sql)
    copiedSqlKey.value = key
    window.setTimeout(() => {
      if (copiedSqlKey.value === key) copiedSqlKey.value = null
    }, 1800)
  } catch {
    // Clipboard unavailable
  }
}

async function handleExport(format: 'csv' | 'md'): Promise<void> {
  if (!report.value) return
  const safeName = (report.value.server_name || 'tejonmap').replace(/[^a-zA-Z0-9_-]+/g, '_')
  const content =
    format === 'csv'
      ? buildAccessGovernanceCSV(report.value, filteredAccounts.value)
      : buildAccessGovernanceMarkdown(report.value, filteredAccounts.value, selectedDbName.value)
  const ext = format === 'csv' ? 'csv' : 'md'
  const filterName = format === 'csv' ? 'CSV (*.csv)' : 'Markdown (*.md)'
  try {
    const savedPath = await api.saveTextExportFile(`accesos_${safeName}.${ext}`, filterName, `*.${ext}`, content)
    if (savedPath) {
      exportNotice.value = t('access.exportedToast', { path: savedPath })
    }
  } catch (err) {
    reportError.value = err instanceof Error ? err.message : String(err)
  }
}

function levelBadgeClass(level: string): string {
  switch (level) {
    case 'admin':
      return 'bg-rose-100 text-rose-900 border-rose-200'
    case 'write':
      return 'bg-amber-100 text-amber-900 border-amber-200'
    case 'execute':
      return 'bg-indigo-100 text-indigo-900 border-indigo-200'
    case 'read':
      return 'bg-emerald-100 text-emerald-900 border-emerald-200'
    case 'deny_only':
      return 'bg-slate-200 text-slate-800 border-slate-300'
    default:
      return 'bg-slate-100 text-slate-600 border-slate-200'
  }
}

function levelLabel(level: string): string {
  switch (level) {
    case 'admin':
      return t('access.levelAdmin')
    case 'write':
      return t('access.levelWrite')
    case 'execute':
      return t('access.levelExecute')
    case 'read':
      return t('access.levelRead')
    case 'deny_only':
      return t('access.levelDeny')
    default:
      return t('access.levelNone')
  }
}

function assocLabel(kind: string, viaRole?: string): string {
  switch (kind) {
    case 'role_permission':
      return t('access.assocRole', { role: viaRole || 'rol' })
    case 'schema_permission':
      return t('access.assocSchema')
    case 'execute_as':
      return t('access.assocExecuteAs')
    default:
      return t('access.assocDirect')
  }
}

watch(selectedServerId, () => {
  selectedDbName.value = ''
  kpiFilter.value = 'all'
  typeFilter.value = 'all'
  roleFilter.value = ''
  sessionsOnly.value = false
  void loadReport()
})

watch([searchNeedle, roleNeedle, sessionsOnly, sortKey, kpiFilter, typeFilter, selectedDbName, hideSystem, report], () => {
  accountLimit.value = ACCOUNT_PAGE
})

onMounted(async () => {
  if (serversStore.servers.length === 0) {
    await serversStore.fetchServers()
  }
  const preferred =
    serversStore.servers.find((s) => Boolean(s.last_scanned_at)) ?? serversStore.servers[0] ?? null
  if (preferred) {
    selectedServerId.value = preferred.id
  }
})
</script>

<template>
  <section class="space-y-5">
    <header class="flex flex-wrap items-start justify-between gap-4">
      <div class="space-y-1">
        <div class="flex items-center gap-2">
          <UserCheck class="h-5 w-5 text-tejon-emerald" />
          <h2 class="text-xl font-bold text-tejon-navy">{{ t('access.title') }}</h2>
        </div>
        <p class="max-w-3xl text-xs text-slate-600">{{ t('access.subtitle') }}</p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <select
          v-model="selectedServerId"
          data-testid="access-server-select"
          :aria-label="t('access.serverLabel')"
          class="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-800 shadow-sm"
        >
          <option value="">{{ t('access.selectServer') }}</option>
          <option v-for="srv in serversStore.servers" :key="srv.id" :value="srv.id">
            {{ srv.name }} ({{ srv.engine.toUpperCase() }})
          </option>
        </select>

        <select
          v-model="selectedDbName"
          data-testid="access-db-select"
          :aria-label="t('access.dbLabel')"
          :disabled="!report"
          class="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-medium text-slate-800 shadow-sm disabled:opacity-50"
        >
          <option value="">{{ t('access.allDatabases', { count: report?.databases.length ?? 0 }) }}</option>
          <option v-for="db in report?.databases ?? []" :key="db.id" :value="db.name">
            {{ db.name }}
          </option>
        </select>

        <button
          type="button"
          :disabled="!selectedServerId || loadingReport"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="loadReport"
        >
          <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': loadingReport }" />
          {{ t('access.refreshBtn') }}
        </button>

        <button
          type="button"
          data-testid="access-export-csv"
          :disabled="!report || filteredAccounts.length === 0"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="handleExport('csv')"
        >
          <Download class="h-3.5 w-3.5" />
          {{ t('access.exportCsvBtn') }}
        </button>

        <button
          type="button"
          data-testid="access-export-md"
          :disabled="!report || filteredAccounts.length === 0"
          class="inline-flex items-center gap-1.5 rounded-lg bg-tejon-navy px-3 py-1.5 text-xs font-semibold text-white hover:bg-slate-800 disabled:opacity-50"
          @click="handleExport('md')"
        >
          <Download class="h-3.5 w-3.5" />
          {{ t('access.exportMdBtn') }}
        </button>
      </div>
    </header>

    <div
      v-if="exportNotice"
      class="rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2 text-xs text-emerald-900"
    >
      {{ exportNotice }}
    </div>

    <div
      v-if="reportError"
      class="rounded-lg border border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-800"
    >
      {{ reportError }}
    </div>

    <div
      class="inline-flex items-center gap-1 rounded-xl border border-slate-200 bg-white p-1 text-xs font-semibold shadow-sm"
      role="tablist"
      :aria-label="t('access.modeLabel')"
    >
      <button
        v-for="mode in (['accounts', 'objects'] as const)"
        :key="mode"
        type="button"
        role="tab"
        class="rounded-lg px-3 py-1.5 transition"
        :class="viewMode === mode ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
        :aria-selected="viewMode === mode"
        :aria-pressed="viewMode === mode"
        :data-testid="`access-mode-${mode}`"
        @click="viewMode = mode"
      >
        {{ t(mode === 'accounts' ? 'access.modeAccounts' : 'access.modeObjects') }}
      </button>
    </div>

    <AccessByObjectPanel v-if="viewMode === 'objects' && selectedServerId" :server-id="selectedServerId" />

    <div
      v-if="serversStore.servers.length === 0 && !loadingReport"
      class="rounded-xl border border-dashed border-slate-300 bg-white p-8 text-center text-sm text-slate-600"
    >
      {{ t('access.noServers') }}
    </div>

    <div v-else-if="loadingReport" class="rounded-xl border border-slate-200 bg-white p-8 text-center text-xs text-slate-500">
      {{ t('access.loading') }}
    </div>

    <template v-else-if="report && viewMode === 'accounts'">
      <!-- Visibility & Limitations Banner -->
      <div
        v-if="report.visibility.level === 'full'"
        data-testid="access-visibility-full"
        class="flex items-center gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50/80 px-4 py-2.5 text-xs text-emerald-900"
      >
        <ShieldCheck class="h-4 w-4 shrink-0 text-emerald-700" />
        <div>
          <strong class="font-semibold">{{ t('access.visFullTitle') }}.</strong>
          <span class="ml-1">{{ t('access.visFullDesc', { date: report.visibility.last_scanned_at || '—' }) }}</span>
        </div>
      </div>

      <div
        v-else
        data-testid="access-visibility-limited"
        class="space-y-2.5 rounded-xl border px-4 py-3 text-xs"
        :class="
          report.visibility.level === 'restricted'
            ? 'border-rose-300 bg-rose-50 text-rose-950'
            : 'border-amber-300 bg-amber-50 text-amber-950'
        "
      >
        <div class="flex items-start gap-2.5">
          <ShieldAlert
            v-if="report.visibility.level === 'restricted'"
            class="mt-0.5 h-4 w-4 shrink-0 text-rose-700"
          />
          <AlertTriangle v-else class="mt-0.5 h-4 w-4 shrink-0 text-amber-700" />
          <div class="space-y-1">
            <p class="font-semibold">
              {{
                report.visibility.level === 'unscanned'
                  ? t('access.visUnscannedTitle')
                  : report.visibility.level === 'restricted'
                    ? t('access.visRestrictedTitle')
                    : t('access.visPartialTitle')
              }}
            </p>
            <p v-if="report.visibility.level === 'unscanned'" class="text-amber-900/90">
              {{ t('access.visUnscannedDesc') }}
            </p>
            <details
              v-else
              :open="report.visibility.limitations.length <= 2"
              class="pt-1"
            >
              <summary class="cursor-pointer font-medium hover:underline">
                {{ t('access.visLimitationsCount', { count: report.visibility.limitations.length }) }}
              </summary>
              <ul class="space-y-2 pt-2">
                <li
                  v-for="(lim, idx) in report.visibility.limitations"
                  :key="`${lim.code}-${idx}`"
                  class="space-y-1 rounded-lg bg-white/75 p-2.5"
                >
                  <div class="flex flex-wrap items-center gap-2">
                    <span class="rounded bg-slate-900 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-white">
                      {{ lim.code }}
                    </span>
                    <span class="font-medium">{{ lim.message }}</span>
                  </div>
                  <div v-if="lim.remediation_sql" class="flex flex-wrap items-center gap-2 pt-1">
                    <span class="text-[11px] text-slate-600">{{ t('access.remediationLabel') }}</span>
                    <code class="rounded bg-slate-900 px-2 py-0.5 font-mono text-[11px] text-emerald-300">
                      {{ lim.remediation_sql }}
                    </code>
                    <button
                      type="button"
                      class="inline-flex items-center gap-1 rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
                      @click="copySql(`${lim.code}-${idx}`, lim.remediation_sql)"
                    >
                      <Check v-if="copiedSqlKey === `${lim.code}-${idx}`" class="h-3 w-3 text-emerald-600" />
                      <Copy v-else class="h-3 w-3" />
                      {{ copiedSqlKey === `${lim.code}-${idx}` ? t('common.copied') : t('access.copySqlBtn') }}
                    </button>
                  </div>
                </li>
              </ul>
            </details>
          </div>
        </div>
      </div>

      <!-- KPI Filter Cards -->
      <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-4 lg:grid-cols-7">
        <button
          v-for="card in [
            { id: 'all' as KpiFilter, label: t('access.kpiTotal'), val: report.summary.total_accounts, tone: 'text-tejon-navy' },
            { id: 'admin' as KpiFilter, label: t('access.kpiAdmin'), val: report.summary.admin_accounts, tone: 'text-rose-700' },
            { id: 'write' as KpiFilter, label: t('access.kpiWrite'), val: report.summary.write_accounts, tone: 'text-amber-700' },
            { id: 'execute' as KpiFilter, label: t('access.kpiExecute'), val: report.summary.execute_accounts, tone: 'text-indigo-700' },
            { id: 'read' as KpiFilter, label: t('access.kpiRead'), val: report.summary.read_only_accounts, tone: 'text-emerald-700' },
            { id: 'undocumented' as KpiFilter, label: t('access.kpiUndocumented'), val: report.summary.undocumented_accounts, tone: 'text-slate-700' },
            { id: 'disabled' as KpiFilter, label: t('access.kpiDisabled'), val: report.summary.disabled_accounts, tone: 'text-slate-500' },
          ]"
          :key="card.id"
          type="button"
          class="rounded-xl border bg-white p-3 text-left shadow-sm transition-all"
          :class="kpiFilter === card.id ? 'border-tejon-emerald ring-1 ring-tejon-emerald' : 'border-slate-200 hover:border-slate-300'"
          @click="kpiFilter = kpiFilter === card.id ? 'all' : card.id"
        >
          <p class="text-[11px] font-medium text-slate-500">{{ card.label }}</p>
          <p class="mt-1 text-xl font-bold" :class="card.tone">{{ card.val }}</p>
        </button>
      </div>

      <!-- Search & Controls -->
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="relative min-w-[260px] flex-1 max-w-md">
          <Search class="pointer-events-none absolute left-3 top-2.5 h-3.5 w-3.5 text-slate-400" />
          <input
            v-model="searchQuery"
            data-testid="access-search-input"
            type="text"
            :placeholder="t('access.searchPlaceholder')"
            class="w-full rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-3 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          />
        </div>

        <div class="flex flex-wrap items-center gap-3">
          <input
            v-model="roleFilter"
            data-testid="access-role-filter"
            type="text"
            list="access-role-suggestions"
            :aria-label="t('access.roleFilterLabel')"
            :title="t('access.roleFilterLabel')"
            :placeholder="t('access.roleFilterPlaceholder')"
            class="w-44 rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
          />
          <datalist id="access-role-suggestions">
            <option v-for="role in roleSuggestions" :key="role" :value="role" />
          </datalist>
          <select
            v-model="typeFilter"
            data-testid="access-type-filter"
            :aria-label="t('access.typeFilterLabel')"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-800"
          >
            <option value="all">{{ t('access.typeAll') }}</option>
            <option value="login">{{ t('access.typeLogin') }}</option>
            <option value="user">{{ t('access.typeUser') }}</option>
            <option value="role">{{ t('access.typeRole') }}</option>
          </select>
          <select
            v-model="sortKey"
            data-testid="access-sort-select"
            :aria-label="t('access.sortLabel')"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-800"
          >
            <option value="level">{{ t('access.sortLevel') }}</option>
            <option value="name">{{ t('access.sortName') }}</option>
            <option value="permissions">{{ t('access.sortPermissions') }}</option>
            <option value="sessions">{{ t('access.sortSessions') }}</option>
          </select>
          <label class="inline-flex items-center gap-2 text-xs text-slate-600">
            <input
              v-model="sessionsOnly"
              data-testid="access-sessions-only"
              type="checkbox"
              class="h-3.5 w-3.5 rounded border-slate-300 text-tejon-emerald"
            />
            <span>{{ t('access.sessionsOnly') }}</span>
          </label>
          <label class="inline-flex items-center gap-2 text-xs text-slate-600">
            <input
              v-model="hideSystem"
              type="checkbox"
              class="h-3.5 w-3.5 rounded border-slate-300 text-tejon-emerald"
            />
            <span>{{ t('access.hideSystem', { count: report.summary.system_principals }) }}</span>
          </label>
          <button
            v-if="hasActiveFilters"
            type="button"
            data-testid="access-clear-filters"
            class="rounded-lg border border-slate-300 bg-white px-2.5 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50"
            @click="clearFilters"
          >
            {{ t('access.clearFilters') }}
          </button>
          <span data-testid="access-count" class="text-xs tabular-nums text-slate-500" aria-live="polite">
            {{ t('access.showingCount', { shown: visibleAccounts.length, total: filteredAccounts.length }) }}
          </span>
        </div>
      </div>

      <!-- Master-Detail Split -->
      <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <!-- Left: Accounts Table -->
        <div class="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:col-span-7">
          <div class="max-h-[620px] overflow-auto">
            <table class="w-full border-collapse text-left text-xs">
              <thead class="sticky top-0 z-10 border-b border-slate-200 bg-slate-50 text-[11px] font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th class="px-3 py-2.5">{{ t('access.colAccount') }}</th>
                  <th class="px-3 py-2.5">{{ t('access.colCustody') }}</th>
                  <th class="px-3 py-2.5">{{ t('access.colLevel') }}</th>
                  <th class="px-3 py-2.5">{{ t('access.colDatabases') }}</th>
                  <th class="px-3 py-2.5 text-right">{{ t('access.colRoutinesObjects') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100">
                <tr v-if="filteredAccounts.length === 0">
                  <td colspan="5" class="px-4 py-8 text-center text-slate-500">
                    {{ t('access.noAccountsMatch') }}
                  </td>
                </tr>
                <tr
                  v-for="acc in visibleAccounts"
                  :key="acc.principal.id"
                  :data-testid="`access-row-${acc.principal.id}`"
                  tabindex="0"
                  :aria-current="selectedPrincipalId === acc.principal.id ? 'true' : undefined"
                  class="cursor-pointer transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-tejon-emerald"
                  :class="
                    selectedPrincipalId === acc.principal.id
                      ? 'bg-emerald-50/80'
                      : 'hover:bg-slate-50'
                  "
                  @click="selectAccount(acc)"
                  @keydown.enter.self="selectAccount(acc)"
                  @keydown.space.self.prevent="selectAccount(acc)"
                >
                  <td class="px-3 py-2.5 align-top">
                    <div class="font-mono font-semibold text-tejon-navy">{{ acc.principal.name }}</div>
                    <div class="mt-0.5 flex flex-wrap items-center gap-1">
                      <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600">
                        {{ formatPrincipalType(acc.principal.principal_type, t) }}
                      </span>
                      <span class="text-[10px] text-slate-500">
                        {{ acc.database_name || t('access.serverScope') }}
                      </span>
                      <span
                        v-if="acc.principal.is_disabled"
                        class="rounded bg-rose-100 px-1.5 py-0.5 text-[10px] font-semibold text-rose-800"
                      >
                        {{ t('access.disabledBadge') }}
                      </span>
                    </div>
                  </td>

                  <td class="px-3 py-2.5 align-top">
                    <div v-if="acc.custody?.assigned_to" class="space-y-0.5">
                      <div class="font-medium text-slate-800">{{ acc.custody.assigned_to }}</div>
                      <div v-if="acc.custody.owner_area || acc.custody.ticket_ref" class="text-[10px] text-slate-500">
                        {{ [acc.custody.owner_area, acc.custody.ticket_ref].filter(Boolean).join(' · ') }}
                      </div>
                    </div>
                    <span
                      v-else
                      class="inline-block whitespace-nowrap rounded-full border border-dashed border-slate-300 px-2 py-0.5 text-[10px] text-slate-500"
                    >
                      {{ t('access.unassignedBadge') }}
                    </span>
                  </td>

                  <td class="px-3 py-2.5 align-top">
                    <span
                      class="inline-block whitespace-nowrap rounded-full border px-2 py-0.5 text-[10px] font-semibold"
                      :class="levelBadgeClass(acc.access_level)"
                    >
                      {{ levelLabel(acc.access_level) }}
                    </span>
                  </td>

                  <td class="max-w-[11rem] break-words px-3 py-2.5 align-top text-[11px] text-slate-600">
                    <span v-if="acc.databases.length > 0">
                      {{ acc.databases.slice(0, 3).join(', ') }}<span v-if="acc.databases.length > 3"> +{{ acc.databases.length - 3 }}</span>
                    </span>
                    <span v-else class="text-slate-400">—</span>
                  </td>

                  <td class="whitespace-nowrap px-3 py-2.5 align-top text-right font-mono text-[11px] text-slate-700">
                    <span :title="t('access.tabRoutines', { count: acc.routine_count })">{{ acc.routine_count }} SP</span>
                    <span class="mx-1 text-slate-300">/</span>
                    <span :title="t('access.tabObjects', { count: acc.object_count })">{{ acc.object_count }} obj</span>
                  </td>
                </tr>
              </tbody>
            </table>
            <button
              v-if="filteredAccounts.length > visibleAccounts.length"
              type="button"
              data-testid="access-show-more"
              class="w-full border-t border-slate-200 bg-slate-50 px-3 py-2 text-xs font-semibold text-tejon-navy hover:bg-slate-100"
              @click="accountLimit += ACCOUNT_PAGE"
            >
              {{ t('access.showMore', { count: Math.min(ACCOUNT_PAGE, filteredAccounts.length - visibleAccounts.length) }) }}
            </button>
          </div>
        </div>

        <!-- Right: Account Detail & Custody Panel -->
        <div class="rounded-xl border border-slate-200 bg-white p-4 shadow-sm lg:col-span-5 lg:max-h-[620px] lg:overflow-y-auto">
          <div v-if="!selectedPrincipalId" class="py-12 text-center text-xs text-slate-500">
            {{ t('access.selectAccountHint') }}
          </div>

          <div v-else-if="loadingDetail" class="py-12 text-center text-xs text-slate-500">
            {{ t('access.detailLoading') }}
          </div>

          <div v-else-if="detailError" class="rounded-lg border border-rose-200 bg-rose-50 p-3 text-xs text-rose-800">
            {{ detailError }}
          </div>

          <div v-else-if="detail" class="space-y-4">
            <div class="border-b border-slate-200 pb-3">
              <div class="flex flex-wrap items-center gap-2">
                <h3 class="font-mono text-base font-bold text-tejon-navy">
                  {{ detail.account.principal.name }}
                </h3>
                <span
                  class="rounded-full border px-2 py-0.5 text-[10px] font-semibold"
                  :class="levelBadgeClass(detail.account.access_level)"
                >
                  {{ levelLabel(detail.account.access_level) }}
                </span>
                <span class="rounded bg-slate-100 px-2 py-0.5 text-[10px] text-slate-600">
                  {{ formatPrincipalType(detail.account.principal.principal_type, t) }}
                </span>
              </div>
              <p class="mt-1 text-[11px] text-slate-500">
                {{ detail.account.database_name || t('access.serverScope') }}
                <span v-if="detail.account.inherited_roles.length > 0">
                  · {{ t('access.colRoles') }}: {{ detail.account.inherited_roles.join(', ') }}
                </span>
              </p>
              <p data-testid="access-summary" class="mt-1.5 text-xs font-medium text-slate-700">
                {{
                  t('access.summaryLine', {
                    dbs: detail.database_access.filter((d) => d.access_level !== 'none').length,
                    routines: detail.routines.length,
                    perms: detail.objects.length,
                    write: detail.objects.filter((o) => o.is_write && o.state !== 'DENY').length,
                  })
                }}
              </p>
              <p
                v-if="accessNotice"
                data-testid="access-notice"
                class="mt-2 rounded-lg border border-sky-200 bg-sky-50 px-2.5 py-1.5 text-[11px] leading-relaxed text-sky-950"
              >
                {{ accessNotice }}
              </p>
            </div>

            <!-- Detail Tabs -->
            <div class="flex flex-wrap gap-1 border-b border-slate-200 pb-2">
              <button
                type="button"
                data-testid="access-tab-objects"
                class="rounded-lg px-2.5 py-1 text-xs font-semibold transition-colors"
                :class="activeDetailTab === 'objects' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
                @click="activeDetailTab = 'objects'"
              >
                {{ t('access.tabObjects', { count: detail.objects.length }) }}
              </button>
              <button
                type="button"
                data-testid="access-tab-routines"
                class="rounded-lg px-2.5 py-1 text-xs font-semibold transition-colors"
                :class="activeDetailTab === 'routines' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
                @click="activeDetailTab = 'routines'"
              >
                {{ t('access.tabRoutines', { count: detail.routines.length }) }}
              </button>
              <button
                type="button"
                data-testid="access-tab-custody"
                class="rounded-lg px-2.5 py-1 text-xs font-semibold transition-colors"
                :class="activeDetailTab === 'custody' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
                @click="activeDetailTab = 'custody'"
              >
                {{ t('access.tabCustody') }}
              </button>
            </div>

            <!-- Tab 1: Custody / Delivery Registry -->
            <form
              v-if="activeDetailTab === 'custody'"
              class="space-y-3"
              @submit.prevent="handleSaveCustody(false)"
            >
              <div>
                <h4 class="text-xs font-bold text-slate-800">{{ t('access.custodyTitle') }}</h4>
                <p class="mt-0.5 text-[11px] text-slate-500">{{ t('access.custodyHint') }}</p>
              </div>

              <div class="space-y-2.5">
                <label class="block space-y-1">
                  <span class="text-[11px] font-semibold text-slate-700">{{ t('access.fieldAssignedTo') }}</span>
                  <input
                    v-model="custodyForm.assigned_to"
                    data-testid="custody-assigned-to"
                    type="text"
                    :placeholder="t('access.fieldAssignedToPlaceholder')"
                    class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
                  />
                </label>

                <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                  <label class="block space-y-1">
                    <span class="text-[11px] font-semibold text-slate-700">{{ t('access.fieldOwnerArea') }}</span>
                    <input
                      v-model="custodyForm.owner_area"
                      data-testid="custody-owner-area"
                      type="text"
                      :placeholder="t('access.fieldOwnerAreaPlaceholder')"
                      class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
                    />
                  </label>
                  <label class="block space-y-1">
                    <span class="text-[11px] font-semibold text-slate-700">{{ t('access.fieldTicketRef') }}</span>
                    <input
                      v-model="custodyForm.ticket_ref"
                      data-testid="custody-ticket-ref"
                      type="text"
                      :placeholder="t('access.fieldTicketRefPlaceholder')"
                      class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
                    />
                  </label>
                </div>

                <div class="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
                  <label class="block space-y-1">
                    <span class="text-[11px] font-semibold text-slate-700">{{ t('access.fieldGrantedAt') }}</span>
                    <input
                      v-model="custodyForm.granted_at"
                      data-testid="custody-granted-at"
                      type="date"
                      class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
                    />
                  </label>
                  <label class="block space-y-1">
                    <span class="text-[11px] font-semibold text-slate-700">{{ t('access.fieldPurpose') }}</span>
                    <input
                      v-model="custodyForm.purpose"
                      data-testid="custody-purpose"
                      type="text"
                      :placeholder="t('access.fieldPurposePlaceholder')"
                      class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
                    />
                  </label>
                </div>

                <label class="block space-y-1">
                  <span class="text-[11px] font-semibold text-slate-700">{{ t('access.fieldNotes') }}</span>
                  <textarea
                    v-model="custodyForm.notes"
                    data-testid="custody-notes"
                    rows="3"
                    :placeholder="t('access.fieldNotesPlaceholder')"
                    class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
                  />
                </label>
              </div>

              <div v-if="custodyError" class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800">
                {{ custodyError }}
              </div>
              <div v-if="custodyMessage" class="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-900">
                {{ custodyMessage }}
              </div>

              <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                <span v-if="detail.account.custody?.updated_at" class="text-[10px] text-slate-400">
                  {{ t('access.custodyUpdatedAt', { date: detail.account.custody.updated_at }) }}
                </span>
                <div class="ml-auto flex items-center gap-2">
                  <button
                    v-if="detail.account.custody"
                    type="button"
                    data-testid="custody-clear-btn"
                    :disabled="savingCustody"
                    class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                    @click="handleSaveCustody(true)"
                  >
                    <Trash2 class="h-3.5 w-3.5" />
                    {{ t('access.clearCustodyBtn') }}
                  </button>
                  <button
                    type="submit"
                    data-testid="custody-save-btn"
                    :disabled="savingCustody"
                    class="rounded-lg bg-tejon-emerald-dark px-3 py-1.5 text-xs font-semibold text-white hover:bg-tejon-emerald disabled:opacity-50"
                  >
                    {{ savingCustody ? t('common.saving') : t('access.saveCustodyBtn') }}
                  </button>
                </div>
              </div>
            </form>

            <!-- Tab 2: Associated SPs & Functions -->
            <div v-else-if="activeDetailTab === 'routines'" class="space-y-3">
              <input
                v-model="routineFilter"
                type="text"
                :placeholder="t('access.routinesFilterPlaceholder')"
                class="w-full rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs focus:border-tejon-emerald focus:outline-none"
              />
              <p v-if="filteredRoutines.length === 0" class="py-6 text-center text-xs text-slate-500">
                {{ t('access.noRoutines') }}
              </p>
              <div v-else class="max-h-[400px] space-y-2 overflow-auto pr-1">
                <div
                  v-for="(rt, idx) in filteredRoutines.slice(0, routineLimit)"
                  :key="`${rt.database_id}-${rt.schema_name}.${rt.routine_name}-${rt.permission_name}-${idx}`"
                  class="rounded-lg border border-slate-200 bg-slate-50/70 p-2.5 text-xs"
                >
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <div class="flex items-center gap-1.5 font-mono font-semibold text-tejon-navy">
                      <Code2 class="h-3.5 w-3.5 text-indigo-600" />
                      <span>{{ rt.schema_name ? `${rt.schema_name}.${rt.routine_name}` : rt.routine_name }}</span>
                    </div>
                    <span
                      class="rounded px-1.5 py-0.5 text-[10px] font-bold"
                      :class="rt.state === 'DENY' ? 'bg-rose-100 text-rose-900' : 'bg-indigo-100 text-indigo-900'"
                    >
                      {{ rt.state }} · {{ rt.permission_name }}
                    </span>
                  </div>
                  <div class="mt-1 flex flex-wrap items-center gap-2 text-[10px] text-slate-500">
                    <span>{{ rt.database_name }}</span>
                    <span>· {{ rt.routine_type }}</span>
                    <span class="rounded bg-white px-1.5 py-0.5 font-medium text-slate-700">
                      {{ assocLabel(rt.association_kind, rt.via_role) }}
                    </span>
                  </div>
                </div>
                <button
                  v-if="filteredRoutines.length > routineLimit"
                  type="button"
                  class="w-full rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-semibold text-tejon-navy hover:bg-slate-100"
                  @click="routineLimit += DETAIL_PAGE"
                >
                  {{ t('access.showMore', { count: Math.min(DETAIL_PAGE, filteredRoutines.length - routineLimit) }) }}
                </button>
              </div>
            </div>

            <!-- Tab 3: Databases, Objects, Roles & Sessions -->
            <div v-else class="max-h-[440px] space-y-4 overflow-auto pr-1 text-xs">
              <div>
                <h4 class="mb-1.5 flex items-center gap-1.5 font-bold text-slate-800">
                  <Database class="h-3.5 w-3.5 text-tejon-emerald" />
                  {{ t('access.dbBreakdownTitle') }}
                </h4>
                <p v-if="detail.database_access.length === 0" class="text-[11px] text-slate-500">
                  {{ t('access.noDbAccess') }}
                </p>
                <div v-else class="flex flex-wrap gap-1.5">
                  <div
                    v-for="dba in detail.database_access"
                    :key="dba.database_name"
                    class="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5"
                  >
                    <div class="flex items-center gap-1.5">
                      <span class="font-semibold text-tejon-navy">{{ dba.database_name }}</span>
                      <span
                        class="rounded-full border px-1.5 py-0.5 text-[10px] font-semibold"
                        :class="levelBadgeClass(dba.access_level)"
                      >
                        {{ levelLabel(dba.access_level) }}
                      </span>
                    </div>
                    <div class="mt-0.5 text-[10px] text-slate-500">
                      {{ dba.permission_count }} perm · {{ dba.routine_count }} SP
                    </div>
                  </div>
                </div>
              </div>

              <div v-if="detail.member_principals.length > 0">
                <h4 class="mb-1.5 flex items-center gap-1.5 font-bold text-slate-800">
                  <Users class="h-3.5 w-3.5 text-slate-600" />
                  {{ t('access.membersTitle') }}
                </h4>
                <div class="flex flex-wrap gap-1.5">
                  <span
                    v-for="m in detail.member_principals"
                    :key="m.id"
                    class="rounded-md bg-slate-100 px-2 py-0.5 font-mono text-[11px] text-slate-700"
                  >
                    {{ m.name }}
                  </span>
                </div>
              </div>

              <div class="space-y-2">
                <h4 class="font-bold text-slate-800">{{ t('access.objectsTitle') }}</h4>
                <input
                  v-model="objectFilter"
                  type="text"
                  :placeholder="t('access.objectsFilterPlaceholder')"
                  class="w-full rounded-lg border border-slate-300 px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
                />
                <div class="flex flex-wrap gap-1.5" role="group" :aria-label="t('access.objectsTitle')">
                  <button
                    v-for="mode in [
                      { id: 'all' as ObjectMode, label: t('access.objModeAll', { count: objectGroups.length }) },
                      { id: 'write' as ObjectMode, label: t('access.objModeWrite', { count: objectGroups.filter((g) => g.hasWrite).length }) },
                      { id: 'deny' as ObjectMode, label: t('access.objModeDeny', { count: objectGroups.filter((g) => g.hasDeny).length }) },
                    ]"
                    :key="mode.id"
                    type="button"
                    :data-testid="`access-objmode-${mode.id}`"
                    :aria-pressed="objectMode === mode.id"
                    class="rounded-full border px-2 py-0.5 text-[11px] font-semibold transition-colors"
                    :class="objectMode === mode.id ? 'border-tejon-navy bg-tejon-navy text-white' : 'border-slate-300 text-slate-600 hover:bg-slate-100'"
                    @click="objectMode = mode.id"
                  >
                    {{ mode.label }}
                  </button>
                </div>
                <p v-if="shownObjectGroups.length === 0" class="text-[11px] text-slate-500">
                  {{ t('access.noObjects') }}
                </p>
                <div v-else class="space-y-1.5">
                  <div
                    v-for="g in shownObjectGroups.slice(0, objectLimit)"
                    :key="g.key"
                    data-testid="access-object-group"
                    class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 px-2.5 py-1.5"
                  >
                    <div class="min-w-0">
                      <div class="break-all font-mono font-medium text-slate-800">
                        {{ g.object_name || g.scope_type }}
                      </div>
                      <div class="text-[10px] text-slate-500">
                        {{ g.database_name || t('access.serverScope') }} · {{ g.object_type }}
                        <span v-if="g.via_role"> · {{ t('access.assocRole', { role: g.via_role }) }}</span>
                      </div>
                    </div>
                    <div class="flex flex-wrap items-center justify-end gap-1">
                      <span
                        v-for="perm in g.perms"
                        :key="`${perm.name}-${perm.deny}`"
                        class="rounded px-1.5 py-0.5 text-[10px] font-semibold"
                        :class="
                          perm.deny
                            ? 'bg-rose-100 text-rose-900'
                            : perm.write
                              ? 'bg-amber-100 text-amber-900'
                              : 'bg-emerald-100 text-emerald-900'
                        "
                        :title="perm.write ? t('access.writeBadge') : undefined"
                      >
                        {{ perm.deny ? `DENY ${perm.name}` : perm.name }}
                      </span>
                    </div>
                  </div>
                  <button
                    v-if="shownObjectGroups.length > objectLimit"
                    type="button"
                    class="w-full rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs font-semibold text-tejon-navy hover:bg-slate-100"
                    @click="objectLimit += DETAIL_PAGE"
                  >
                    {{ t('access.showMore', { count: Math.min(DETAIL_PAGE, shownObjectGroups.length - objectLimit) }) }}
                  </button>
                </div>
              </div>

              <div>
                <h4 class="mb-1.5 font-bold text-slate-800">{{ t('access.sessionsTitle') }}</h4>
                <p v-if="detail.sessions.length === 0" class="text-[11px] text-slate-500">
                  {{ t('access.noSessions') }}
                </p>
                <ul v-else class="space-y-1">
                  <li
                    v-for="s in detail.sessions"
                    :key="s.id"
                    class="rounded bg-slate-50 px-2.5 py-1.5 text-[11px] text-slate-700"
                  >
                    <strong class="font-semibold">{{ s.database_name || '—' }}</strong> —
                    {{
                      t('access.sessionRow', {
                        count: s.session_count,
                        app: s.app_name || '—',
                        host: s.client_host || s.client_ip || '—',
                      })
                    }}
                  </li>
                </ul>
              </div>
            </div>
          </div>
        </div>
      </div>
    </template>
  </section>
</template>
