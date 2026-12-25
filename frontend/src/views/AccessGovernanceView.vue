<script setup lang="ts">
import { computed, onActivated, onDeactivated, onMounted, reactive, ref, shallowRef, watch, type Ref } from 'vue'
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
  X,
} from 'lucide-vue-next'
import AccessByObjectPanel from '../components/AccessByObjectPanel.vue'
import AccessDatabaseBreakdown from '../components/AccessDatabaseBreakdown.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { useI18n } from '../i18n'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import { formatLocalDateTime } from '../utils/dateFormat'
import { formatPrincipalType } from '../utils/principals'
import { buildAccessGovernanceCSV, buildAccessGovernanceMarkdown } from '../utils/accessExport'
import {
  accessLevelRank,
  describeRoleMeaning,
  effectiveAccountAccessLevel,
  isRoleSummary,
  unifyAccessPrincipals,
  type UnifiedAccessRow,
} from '../utils/roleDescriptions'
import {
  api,
  type AccessAccountSummary,
  type AccessGovernanceReport,
  type PrincipalAccessDetail,
} from '../types/api'

type ViewMode = 'accounts' | 'roles' | 'objects'
type KpiFilter = 'all' | 'admin' | 'write' | 'execute' | 'read' | 'undocumented' | 'disabled'
type DetailTab = 'databases' | 'objects' | 'routines' | 'custody'
type TypeFilter = 'all' | 'login' | 'user' | 'server_role' | 'db_role'
type ObjectMode = 'all' | 'write' | 'deny'
type SortKey = 'level' | 'name' | 'permissions' | 'sessions'
// Render caps: a server can expose thousands of principals and a role like PUBLIC thousands of grants.
const ACCOUNT_PAGE = 200
const DETAIL_PAGE = 100
const ROLE_SUGGESTIONS = 50
const FILTER_DEBOUNCE_MS = 200

const { t, locale } = useI18n()
const fmtDate = (raw: string | null | undefined): string => formatLocalDateTime(raw, locale.value)
const appStore = useAppStore()
const serversStore = useServersStore()

const selectedServerId = ref('')
// 'accounts' = logins/users, 'roles' = server/DB roles, 'objects' = reverse lookup by table/view/SP.
const viewMode = ref<ViewMode>('accounts')
const selectedDbName = ref('')
const searchQuery = ref('')
const hideSystem = ref(true)
const unifyDuplicates = ref(true)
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
const selectedMergedIds = ref<string[]>([])
const loadingDetail = ref(false)
const detailError = ref<string | null>(null)
// Shallow: a single principal can hold thousands of object/routine permissions; avoid deep reactive proxies.
const detail = shallowRef<PrincipalAccessDetail | null>(null)
const activeDetailTab = ref<DetailTab>('databases')
const detailDbFilter = ref('')
const routineFilter = ref('')
const objectFilter = ref('')
const memberFilter = ref('')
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
let custodySaveSeq = 0
const showClearCustodyConfirm = ref(false)
const isViewActive = ref(true)
let loadedCatalogVersion = -1

function clearDetailState(): void {
  detailSeq++
  detail.value = null
  loadingDetail.value = false
  detailError.value = null
}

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
    reportSeq++
    report.value = null
    loadingReport.value = false
    reportError.value = null
    selectedPrincipalId.value = ''
    selectedMergedIds.value = []
    clearDetailState()
    syncFormFromAccount(null)
    return
  }
  const seq = ++reportSeq
  clearDetailState()
  loadingReport.value = true
  reportError.value = null
  exportNotice.value = null
  try {
    const res = await api.getServerAccessGovernance(srvId)
    if (seq !== reportSeq) return
    report.value = res
    loadedCatalogVersion = serversStore.catalogVersion
    loadingReport.value = false
    if (selectedDbName.value && !res.databases.some((d) => d.name === selectedDbName.value)) {
      selectedDbName.value = ''
    }
    const existingRow = activeUnified.value.rows.find((r) => r.summary.principal.id === selectedPrincipalId.value)
    if (existingRow) {
      selectedMergedIds.value = existingRow.mergedIds
      void loadDetail(existingRow.summary.principal.id, existingRow.mergedIds)
    } else {
      const firstVisible =
        activeUnified.value.rows.find((r) => !r.summary.is_system) ?? activeUnified.value.rows[0] ?? null
      if (firstVisible) {
        void selectRow(firstVisible)
      } else {
        selectedPrincipalId.value = ''
        selectedMergedIds.value = []
        clearDetailState()
        syncFormFromAccount(null)
      }
    }
  } catch (err) {
    if (seq !== reportSeq) return
    reportError.value = err instanceof Error ? err.message : String(err)
    report.value = null
    selectedPrincipalId.value = ''
    selectedMergedIds.value = []
    clearDetailState()
  } finally {
    if (seq === reportSeq) loadingReport.value = false
  }
}

async function loadDetail(principalID: string, mergedIds: string[] = []): Promise<void> {
  const srvId = selectedServerId.value.trim()
  if (!srvId || !principalID) {
    clearDetailState()
    return
  }
  const seq = ++detailSeq
  loadingDetail.value = true
  detailError.value = null
  try {
    const res =
      mergedIds.length > 1
        ? await api.getConsolidatedPrincipalAccessDetail(srvId, mergedIds)
        : await api.getPrincipalAccessDetail(srvId, principalID)
    if (seq !== detailSeq) return
    detail.value = res
    if (activeDetailTab.value === 'databases' && res.database_access.length === 0) {
      activeDetailTab.value = 'objects'
    }
    syncFormFromAccount(res.account)
  } catch (err) {
    if (seq !== detailSeq) return
    detailError.value = err instanceof Error ? err.message : String(err)
    detail.value = null
  } finally {
    if (seq === detailSeq) loadingDetail.value = false
  }
}

async function selectRow(row: UnifiedAccessRow): Promise<void> {
  selectedPrincipalId.value = row.summary.principal.id
  selectedMergedIds.value = row.mergedIds
  detailDbFilter.value = ''
  routineFilter.value = ''
  objectFilter.value = ''
  memberFilter.value = ''
  objectMode.value = 'all'
  routineLimit.value = DETAIL_PAGE
  objectLimit.value = DETAIL_PAGE
  syncFormFromAccount(row.summary)
  await loadDetail(row.summary.principal.id, row.mergedIds)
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
      (acc.assumable_roles ?? []).join(' '),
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

const activeListMode = computed<'accounts' | 'roles'>(() => (viewMode.value === 'roles' ? 'roles' : 'accounts'))

const accountsUnified = computed(() =>
  unifyAccessPrincipals(report.value?.accounts ?? [], 'accounts', unifyDuplicates.value, report.value?.engine)
)
const rolesUnified = computed(() =>
  unifyAccessPrincipals(report.value?.accounts ?? [], 'roles', unifyDuplicates.value, report.value?.engine)
)
const activeUnified = computed(() =>
  activeListMode.value === 'roles' ? rolesUnified.value : accountsUnified.value
)

const accountsTabCount = computed(() =>
  accountsUnified.value.rows.filter((r) => !hideSystem.value || !r.summary.is_system).length
)
const rolesTabCount = computed(() =>
  rolesUnified.value.rows.filter((r) => !hideSystem.value || !r.summary.is_system).length
)
const systemCountInTab = computed(() =>
  activeUnified.value.rows.filter((r) => r.summary.is_system).length
)
const scopedBaseRows = computed<UnifiedAccessRow[]>(() =>
  activeUnified.value.rows.filter((r) => !hideSystem.value || !r.summary.is_system)
)

function displayedLevel(acc: AccessAccountSummary): string {
  return effectiveAccountAccessLevel(acc, selectedDbName.value)
}

const activeKpis = computed(() => {
  const dbNeedle = selectedDbName.value.trim().toLowerCase()
  const list = dbNeedle
    ? scopedBaseRows.value.filter((row) => {
        const acc = row.summary
        return (
          (acc.database_name || '').toLowerCase() === dbNeedle ||
          acc.databases.some((d) => d.toLowerCase() === dbNeedle)
        )
      })
    : scopedBaseRows.value
  let admin = 0
  let write = 0
  let execute = 0
  let read = 0
  let undocumented = 0
  let disabled = 0
  for (const row of list) {
    const acc = row.summary
    if (acc.principal.is_disabled) disabled++
    if (!acc.custody?.assigned_to?.trim()) undocumented++
    switch (displayedLevel(acc)) {
      case 'admin':
        admin++
        break
      case 'write':
        write++
        break
      case 'execute':
        execute++
        break
      case 'read':
        read++
        break
    }
  }
  return { total: list.length, admin, write, execute, read, undocumented, disabled }
})

const matchingRows = computed<UnifiedAccessRow[]>(() => {
  const list = activeUnified.value.rows
  const dbNeedle = selectedDbName.value.trim().toLowerCase()
  const q = searchNeedle.value
  const roleNeedleValue = roleNeedle.value
  // A full role name selects exactly that role; partial text narrows by any role containing it.
  const roleExact = Boolean(roleNeedleValue) && roleNames.value.some((r) => r.toLowerCase() === roleNeedleValue)

  return list.filter((row) => {
    const acc = row.summary
    if (hideSystem.value && acc.is_system && !q) return false
    if (typeFilter.value === 'login' && row.originKind !== 'server_login') return false
    if (typeFilter.value === 'user' && row.originKind !== 'db_user') return false
    if (typeFilter.value === 'server_role' && row.originKind !== 'server_role') return false
    if (typeFilter.value === 'db_role' && row.originKind !== 'db_role') return false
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

    const lv = displayedLevel(acc)
    switch (kpiFilter.value) {
      case 'admin':
        if (lv !== 'admin') return false
        break
      case 'write':
        if (lv !== 'write') return false
        break
      case 'execute':
        if (lv !== 'execute' && acc.routine_count === 0) return false
        break
      case 'read':
        if (lv !== 'read') return false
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
const filteredRows = computed<UnifiedAccessRow[]>(() => {
  const list = matchingRows.value
  switch (sortKey.value) {
    case 'name':
      return [...list].sort((a, b) => nameCollator.compare(a.summary.principal.name, b.summary.principal.name))
    case 'permissions':
      return [...list].sort((a, b) => b.summary.permission_count - a.summary.permission_count)
    case 'sessions':
      return [...list].sort((a, b) => b.summary.active_session_count - a.summary.active_session_count)
    default:
      if (!selectedDbName.value.trim()) return list
      return [...list].sort((a, b) => accessLevelRank(displayedLevel(a.summary)) - accessLevelRank(displayedLevel(b.summary)))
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

const visibleRows = computed(() => filteredRows.value.slice(0, accountLimit.value))

const totalInScope = computed(() => scopedBaseRows.value.length)
const hiddenByFilters = computed(() => Math.max(0, totalInScope.value - filteredRows.value.length))

const selectedRowMeta = computed<UnifiedAccessRow | null>(
  () => activeUnified.value.rows.find((r) => r.summary.principal.id === selectedPrincipalId.value) ?? null
)

const selectedRoleMeaning = computed<string | null>(() => {
  if (!detail.value || !isRoleSummary(detail.value.account)) return null
  const acc = detail.value.account
  const scope = acc.database_name || acc.principal.database_id ? 'database' : 'server'
  return describeRoleMeaning(acc.principal.name, t, report.value?.engine, scope)
})

function custodySourceLabel(acc: AccessAccountSummary | null | undefined): string {
  if (!acc?.custody_inherited) return ''
  const dbPart = acc.custody_source_database === '_server'
    ? t('access.serverScope')
    : acc.custody_source_database || ''
  const prinPart = acc.custody_source_principal || acc.principal.name
  return dbPart ? `${dbPart} / ${prinPart}` : prinPart
}

const detailIdentityText = computed<string>(() => {
  const d = detail.value
  if (!d) return ''
  const acc = d.account
  const typeLabel = formatPrincipalType(acc.principal.principal_type, t)
  const mergedCount = selectedRowMeta.value?.mergedCount ?? Math.max(1, selectedMergedIds.value.length)

  if (isRoleSummary(acc)) {
    if (!acc.database_name && !acc.principal.database_id) {
      return t('access.identityServerRole', { type: typeLabel })
    }
    if (mergedCount > 1) {
      return t('access.identityDbRoleUnified', { type: typeLabel, count: mergedCount })
    }
    return t('access.identityDbRole', { type: typeLabel, db: acc.database_name || t('access.serverScope') })
  }

  if (!acc.database_name && !acc.principal.database_id) {
    const linked = acc.linked_db_user_count ?? 0
    return linked > 0
      ? t('access.identityServerLogin', { type: typeLabel, count: linked })
      : t('access.identityServerLoginOnly', { type: typeLabel })
  }
  if (mergedCount > 1) {
    return t('access.identityDbUserUnified', { type: typeLabel, count: mergedCount })
  }
  if (acc.linked_login_id) {
    return t('access.identityDbUserLinked', { type: typeLabel, db: acc.database_name || t('access.serverScope') })
  }
  if (acc.possible_login_name) {
    return `${t('access.identityDbUser', { type: typeLabel, db: acc.database_name || t('access.serverScope') })} ${t('access.possibleSameLoginDetail', { login: acc.possible_login_name })}`
  }
  return t('access.identityDbUser', { type: typeLabel, db: acc.database_name || t('access.serverScope') })
})

const effectiveDetailDb = computed(() => (detailDbFilter.value || selectedDbName.value).trim())

const filteredRoutines = computed(() => {
  const list = detail.value?.routines ?? []
  const q = routineFilter.value.trim().toLowerCase()
  const dbNeedle = effectiveDetailDb.value.toLowerCase()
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
  const dbNeedle = effectiveDetailDb.value.toLowerCase()
  return list.filter((o) => {
    if (dbNeedle && o.database_name && o.database_name.toLowerCase() !== dbNeedle) return false
    if (!q) return true
    return `${o.database_name} ${o.object_name} ${o.object_type} ${o.permission_name} ${o.state} ${o.via_role ?? ''}`
      .toLowerCase()
      .includes(q)
  })
})

const filteredMembers = computed(() => {
  const list = detail.value?.member_principals ?? []
  const q = memberFilter.value.trim().toLowerCase()
  if (!q) return list
  return list.filter((m) => m.name.toLowerCase().includes(q))
})

function handleSelectDetailDb(dbName: string): void {
  if (detailDbFilter.value === dbName) {
    detailDbFilter.value = ''
    return
  }
  detailDbFilter.value = dbName
  objectLimit.value = DETAIL_PAGE
  routineLimit.value = DETAIL_PAGE
  const dbLower = dbName.toLowerCase()
  const hasObjs = (detail.value?.objects ?? []).some((o) => o.database_name.toLowerCase() === dbLower)
  const hasRts = (detail.value?.routines ?? []).some((r) => r.database_name.toLowerCase() === dbLower)
  activeDetailTab.value = !hasObjs && hasRts ? 'routines' : 'objects'
}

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
  const currentReport = report.value
  if (!activeAcc || !currentReport) return

  // N12: snapshot target identity & sequence BEFORE await so slow saves never overwrite another account/server.
  const targetServerId = currentReport.server_id
  const targetPrincipalId = activeAcc.principal.id
  const targetCustodyKey = activeAcc.custody_key
  const targetMergedIds = [...selectedMergedIds.value]
  const targetDetailSeq = detailSeq
  const clearSourceKey = clearAll && activeAcc.custody_inherited ? (activeAcc.custody_source_key ?? '') : ''
  const saveSeq = ++custodySaveSeq

  savingCustody.value = true
  custodyMessage.value = null
  custodyError.value = null
  showClearCustodyConfirm.value = false
  try {
    const isUnifiedMulti = targetMergedIds.length > 1
    let custodyDBName = activeAcc.database_name
    if (isUnifiedMulti) {
      const parts = targetCustodyKey.split('/')
      const dbPart = parts.length >= 3 ? (parts[1] ?? '') : activeAcc.database_name
      custodyDBName = dbPart === '_server' ? '' : dbPart
    }
    const saved = await api.savePrincipalCustody({
      server_id: targetServerId,
      database_name: custodyDBName,
      principal_name: activeAcc.principal.name,
      assigned_to: clearAll ? '' : custodyForm.assigned_to,
      owner_area: clearAll ? '' : custodyForm.owner_area,
      ticket_ref: clearAll ? '' : custodyForm.ticket_ref,
      granted_at: clearAll ? '' : custodyForm.granted_at,
      purpose: clearAll ? '' : custodyForm.purpose,
      notes: clearAll ? '' : custodyForm.notes,
      clear_source_key: clearSourceKey || undefined,
    })
    const hasData = Boolean(
      saved.assigned_to || saved.owner_area || saved.ticket_ref || saved.granted_at || saved.purpose || saved.notes
    )
    const nextCustody = hasData ? saved : null
    const stillSameSelection =
      report.value?.server_id === targetServerId &&
      selectedPrincipalId.value === targetPrincipalId &&
      detail.value?.account.principal.id === targetPrincipalId &&
      detailSeq === targetDetailSeq

    if (report.value?.server_id === targetServerId) {
      const caseInsensitive = report.value.engine.toLowerCase() === 'mssql'
      const keyEq = (a: string | undefined, b: string | undefined) => {
        const av = (a ?? '').trim()
        const bv = (b ?? '').trim()
        return caseInsensitive ? av.toLowerCase() === bv.toLowerCase() : av === bv
      }
      const mergedSet = new Set(targetMergedIds)
      const updatedAccounts = report.value.accounts.map((acc) => {
        const matchesDirect = keyEq(acc.custody_key, targetCustodyKey) || mergedSet.has(acc.principal.id)
        const matchesClearedSource = Boolean(
          clearSourceKey &&
            (keyEq(acc.custody_key, clearSourceKey) || keyEq(acc.custody_source_key, clearSourceKey))
        )
        if (!matchesDirect && !matchesClearedSource) return acc
        return {
          ...acc,
          custody: nextCustody,
          custody_inherited: false,
          custody_source_key: '',
          custody_source_database: '',
          custody_source_principal: '',
        }
      })
      const nonSys = updatedAccounts.filter((a) => !a.is_system && !a.linked_login_id && !isRoleSummary(a))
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
    if (stillSameSelection && detail.value) {
      detail.value = {
        ...detail.value,
        account: {
          ...detail.value.account,
          custody: nextCustody,
          custody_inherited: false,
          custody_source_key: '',
          custody_source_database: '',
          custody_source_principal: '',
        },
      }
      syncFormFromAccount(detail.value.account)
      custodyMessage.value = clearAll ? t('access.custodyCleared') : t('access.custodySaved')
    }
  } catch (err) {
    if (
      report.value?.server_id === targetServerId &&
      selectedPrincipalId.value === targetPrincipalId &&
      detailSeq === targetDetailSeq
    ) {
      custodyError.value = err instanceof Error ? err.message : String(err)
    }
  } finally {
    if (saveSeq === custodySaveSeq) savingCustody.value = false
  }
}

async function copySql(key: string, sql: string): Promise<void> {
  reportError.value = null
  try {
    await navigator.clipboard.writeText(sql)
    copiedSqlKey.value = key
    window.setTimeout(() => {
      if (copiedSqlKey.value === key) copiedSqlKey.value = null
    }, 1800)
  } catch {
    reportError.value = t('common.clipboardCopyFailed')
  }
}

async function handleExport(format: 'csv' | 'md'): Promise<void> {
  if (!report.value) return
  const redactHosts = appStore.enterprisePolicy.enforce_host_redaction
  const safeName = redactHosts
    ? 'HOST_01'
    : (report.value.server_name || 'tejonmap').replace(/[^a-zA-Z0-9_-]+/g, '_')
  const exportSummaries = filteredRows.value.map((r) => r.summary)
  const content =
    format === 'csv'
      ? buildAccessGovernanceCSV(report.value, exportSummaries, { redactHosts, dbFilter: selectedDbName.value })
      : buildAccessGovernanceMarkdown(report.value, exportSummaries, selectedDbName.value, { redactHosts, dbFilter: selectedDbName.value })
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
    case 'no_login':
      return 'bg-rose-50 text-rose-800 border-rose-300'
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
    case 'no_login':
      return t('access.levelNoLogin')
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

watch(viewMode, (next) => {
  if (next === 'objects') return
  typeFilter.value = 'all'
  kpiFilter.value = 'all'
  detailDbFilter.value = ''
  const existsInTab = activeUnified.value.rows.some((r) => r.summary.principal.id === selectedPrincipalId.value)
  if (!existsInTab) {
    const first =
      activeUnified.value.rows.find((r) => !hideSystem.value || !r.summary.is_system) ??
      activeUnified.value.rows[0] ??
      null
    if (first) {
      void selectRow(first)
    } else {
      selectedPrincipalId.value = ''
      selectedMergedIds.value = []
      clearDetailState()
      syncFormFromAccount(null)
    }
  }
})

watch(
  [searchNeedle, roleNeedle, sessionsOnly, sortKey, kpiFilter, typeFilter, selectedDbName, hideSystem, unifyDuplicates, viewMode, report],
  () => {
    accountLimit.value = ACCOUNT_PAGE
  }
)

function refreshIfCatalogStale(): void {
  const curVer = serversStore.catalogVersion
  if (curVer === loadedCatalogVersion) return
  loadedCatalogVersion = curVer
  const stillExists = serversStore.servers.some((s) => s.id === selectedServerId.value)
  if (!stillExists) {
    const preferred =
      serversStore.servers.find((s) => Boolean(s.last_scanned_at)) ?? serversStore.servers[0] ?? null
    selectedServerId.value = preferred?.id ?? ''
    return
  }
  if (selectedServerId.value) {
    void loadReport()
  }
}

watch(
  () => serversStore.catalogVersion,
  () => {
    if (isViewActive.value) refreshIfCatalogStale()
  }
)

onActivated(() => {
  isViewActive.value = true
  refreshIfCatalogStale()
})

onDeactivated(() => {
  isViewActive.value = false
})

onMounted(async () => {
  isViewActive.value = true
  if (serversStore.servers.length === 0) {
    await serversStore.fetchServers()
  }
  loadedCatalogVersion = serversStore.catalogVersion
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
          :disabled="!report || filteredRows.length === 0"
          class="inline-flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50"
          @click="handleExport('csv')"
        >
          <Download class="h-3.5 w-3.5" />
          {{ t('access.exportCsvBtn') }}
        </button>

        <button
          type="button"
          data-testid="access-export-md"
          :disabled="!report || filteredRows.length === 0"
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
      data-testid="access-report-error"
      role="alert"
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
        v-for="tab in [
          {
            id: 'accounts' as ViewMode,
            label: report ? t('access.modeAccountsCount', { count: accountsTabCount }) : t('access.modeAccounts'),
          },
          {
            id: 'roles' as ViewMode,
            label: report ? t('access.modeRolesCount', { count: rolesTabCount }) : t('access.typeRole'),
          },
          {
            id: 'objects' as ViewMode,
            label: t('access.modeObjects'),
          },
        ]"
        :key="tab.id"
        type="button"
        role="tab"
        class="rounded-lg px-3 py-1.5 transition"
        :class="viewMode === tab.id ? 'bg-tejon-navy text-white shadow-sm' : 'text-slate-600 hover:bg-slate-100 hover:text-tejon-navy'"
        :aria-selected="viewMode === tab.id"
        :aria-pressed="viewMode === tab.id"
        :data-testid="`access-mode-${tab.id}`"
        @click="viewMode = tab.id"
      >
        {{ tab.label }}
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

    <template v-else-if="report && viewMode !== 'objects'">
      <!-- Visibility & Limitations Banner -->
      <div
        v-if="report.visibility.level === 'full'"
        data-testid="access-visibility-full"
        class="flex items-center gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50/80 px-4 py-2.5 text-xs text-emerald-900"
      >
        <ShieldCheck class="h-4 w-4 shrink-0 text-emerald-700" />
        <div>
          <strong class="font-semibold">{{ t('access.visFullTitle') }}.</strong>
          <span class="ml-1">{{ t('access.visFullDesc', { date: fmtDate(report.visibility.last_scanned_at) || '—' }) }}</span>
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
      <div class="grid grid-cols-2 gap-2.5 sm:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-7">
        <button
          v-for="card in [
            { id: 'all' as KpiFilter, label: activeListMode === 'roles' ? t('access.kpiTotalRoles') : t('access.kpiTotal'), val: activeKpis.total, tone: 'text-tejon-navy' },
            { id: 'admin' as KpiFilter, label: t('access.kpiAdmin'), val: activeKpis.admin, tone: 'text-rose-700' },
            { id: 'write' as KpiFilter, label: t('access.kpiWrite'), val: activeKpis.write, tone: 'text-amber-700' },
            { id: 'execute' as KpiFilter, label: t('access.kpiExecute'), val: activeKpis.execute, tone: 'text-indigo-700' },
            { id: 'read' as KpiFilter, label: t('access.kpiRead'), val: activeKpis.read, tone: 'text-emerald-700' },
            { id: 'undocumented' as KpiFilter, label: t('access.kpiUndocumented'), val: activeKpis.undocumented, tone: 'text-slate-700' },
            { id: 'disabled' as KpiFilter, label: t('access.kpiDisabled'), val: activeKpis.disabled, tone: 'text-slate-500' },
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
      <div class="space-y-2.5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="relative min-w-[200px] flex-1 max-w-md">
            <Search class="pointer-events-none absolute left-3 top-2.5 h-3.5 w-3.5 text-slate-400" />
            <input
              v-model="searchQuery"
              data-testid="access-search-input"
              type="text"
              :placeholder="t('access.searchPlaceholder')"
              class="w-full rounded-lg border border-slate-300 bg-white py-1.5 pl-8 pr-3 text-xs text-slate-800 focus:border-tejon-emerald focus:outline-none"
            />
          </div>

          <div class="flex flex-wrap items-center gap-2.5">
            <input
              v-if="activeListMode === 'accounts'"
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
              <template v-if="activeListMode === 'accounts'">
                <option value="all">{{ t('access.typeAll') }}</option>
                <option value="login">{{ t('access.typeLogin') }}</option>
                <option value="user">{{ t('access.typeUser') }}</option>
              </template>
              <template v-else>
                <option value="all">{{ t('access.typeRoleAll') }}</option>
                <option value="server_role">{{ t('access.typeServerRole') }}</option>
                <option value="db_role">{{ t('access.typeDbRole') }}</option>
              </template>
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
            <label v-if="activeListMode === 'accounts'" class="inline-flex items-center gap-2 text-xs text-slate-600">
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
                v-model="unifyDuplicates"
                data-testid="access-unify-toggle"
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-slate-300 text-tejon-emerald"
              />
              <span>
                {{
                  activeUnified.foldedCount > 0
                    ? t('access.unifyToggleWithCount', { count: activeUnified.foldedCount })
                    : t('access.unifyToggle')
                }}
              </span>
            </label>
            <label class="inline-flex items-center gap-2 text-xs text-slate-600">
              <input
                v-model="hideSystem"
                data-testid="access-hide-system"
                type="checkbox"
                class="h-3.5 w-3.5 rounded border-slate-300 text-tejon-emerald"
              />
              <span>{{ t('access.hideSystem', { count: systemCountInTab }) }}</span>
            </label>
          </div>
        </div>

        <!-- Dedicated Total vs Filtered Count Bar -->
        <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200 bg-slate-50/80 px-3 py-1.5 text-xs">
          <div class="flex flex-wrap items-center gap-2">
            <span
              data-testid="access-count"
              class="font-semibold tabular-nums"
              :class="hasActiveFilters ? 'text-tejon-navy' : 'text-slate-700'"
              aria-live="polite"
            >
              <template v-if="hasActiveFilters">
                {{
                  t(activeListMode === 'roles' ? 'access.countFilteredRoles' : 'access.countFilteredAccounts', {
                    filtered: filteredRows.length,
                    total: totalInScope,
                    hidden: hiddenByFilters,
                  })
                }}
              </template>
              <template v-else>
                {{
                  t(activeListMode === 'roles' ? 'access.countTotalRoles' : 'access.countTotalAccounts', {
                    total: totalInScope,
                  })
                }}
              </template>
            </span>
            <span
              v-if="visibleRows.length < filteredRows.length"
              class="rounded-full bg-slate-200 px-2 py-0.5 text-[10px] font-medium tabular-nums text-slate-700"
            >
              {{ t('access.countPaginatedNote', { shown: visibleRows.length }) }}
            </span>
            <span
              v-if="unifyDuplicates && activeUnified.foldedCount > 0"
              data-testid="access-folded-badge"
              class="rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 text-[10px] font-semibold tabular-nums text-emerald-800"
            >
              {{ t('access.countFoldedNote', { count: activeUnified.foldedCount }) }}
            </span>
          </div>

          <button
            v-if="hasActiveFilters"
            type="button"
            data-testid="access-clear-filters"
            class="inline-flex items-center gap-1 rounded-md border border-slate-300 bg-white px-2.5 py-1 text-[11px] font-semibold text-slate-700 hover:bg-slate-100"
            @click="clearFilters"
          >
            <X class="h-3 w-3" />
            {{ t('access.clearFilters') }}
          </button>
        </div>
      </div>

      <!-- Master-Detail Split -->
      <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <!-- Left: Accounts / Roles Table -->
        <div class="min-w-0 overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm lg:col-span-7">
          <div class="max-h-[620px] overflow-auto">
            <table class="w-full border-collapse text-left text-xs">
              <thead class="sticky top-0 z-10 border-b border-slate-200 bg-slate-50 text-[11px] font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  <th class="px-3 py-2.5">{{ activeListMode === 'roles' ? t('access.colRole') : t('access.colAccount') }}</th>
                  <th class="px-3 py-2.5">{{ activeListMode === 'roles' ? t('access.colMembers') : t('access.colCustody') }}</th>
                  <th class="px-3 py-2.5">{{ selectedDbName ? t('access.colLevelDb', { db: selectedDbName }) : t('access.colLevel') }}</th>
                  <th class="px-3 py-2.5">{{ t('access.colDatabases') }}</th>
                  <th class="px-3 py-2.5 text-right">{{ t('access.colRoutinesObjects') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100">
                <tr v-if="filteredRows.length === 0">
                  <td colspan="5" class="px-4 py-8 text-center text-slate-500">
                    {{ t('access.noAccountsMatch') }}
                  </td>
                </tr>
                <tr
                  v-for="row in visibleRows"
                  :key="row.summary.principal.id"
                  :data-testid="`access-row-${row.summary.principal.id}`"
                  tabindex="0"
                  :aria-current="selectedPrincipalId === row.summary.principal.id ? 'true' : undefined"
                  class="cursor-pointer transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-tejon-emerald"
                  :class="
                    selectedPrincipalId === row.summary.principal.id
                      ? 'bg-emerald-50/80'
                      : 'hover:bg-slate-50'
                  "
                  @click="selectRow(row)"
                  @keydown.enter.self="selectRow(row)"
                  @keydown.space.self.prevent="selectRow(row)"
                >
                  <td class="px-3 py-2.5 align-top">
                    <div class="font-mono font-semibold text-tejon-navy">{{ row.summary.principal.name }}</div>
                    <div class="mt-0.5 flex flex-wrap items-center gap-1">
                      <span
                        class="rounded px-1.5 py-0.5 text-[10px] font-semibold"
                        :class="
                          row.originKind === 'server_login'
                            ? 'bg-indigo-100 text-indigo-900'
                            : row.originKind === 'db_user'
                              ? 'bg-teal-100 text-teal-900'
                              : row.originKind === 'server_role'
                                ? 'bg-violet-100 text-violet-900'
                                : 'bg-amber-100 text-amber-900'
                        "
                      >
                        {{
                          row.originKind === 'server_login'
                            ? t('access.originServerLogin')
                            : row.originKind === 'db_user'
                              ? t('access.originDbUser')
                              : row.originKind === 'server_role'
                                ? t('access.originServerRole')
                                : t('access.originDbRole')
                        }}
                      </span>
                      <span class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600">
                        {{ formatPrincipalType(row.summary.principal.principal_type, t) }}
                      </span>
                      <span
                        v-if="row.originKind === 'server_login' && (row.summary.linked_db_user_count ?? 0) > 0"
                        class="text-[10px] text-slate-500"
                      >
                        · {{ t('access.linkedUsersSub', { count: row.summary.linked_db_user_count ?? 0 }) }}
                      </span>
                      <span
                        v-else-if="row.mergedCount > 1"
                        class="rounded bg-emerald-100 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-900"
                      >
                        {{ t('access.unifiedMultiDbBadge', { count: row.mergedCount }) }}
                      </span>
                      <span
                        v-else-if="row.linkedToLogin"
                        class="rounded bg-slate-200 px-1.5 py-0.5 text-[10px] font-medium text-slate-700"
                      >
                        {{ t('access.linkedToLoginBadge') }}
                      </span>
                      <span
                        v-else-if="row.summary.possible_login_name"
                        data-testid="possible-same-login-badge"
                        class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
                      >
                        {{ t('access.possibleSameLoginBadge') }}
                      </span>
                      <span v-else class="text-[10px] text-slate-500">
                        {{ row.summary.database_name || t('access.serverOnlyScope') }}
                      </span>
                      <span
                        v-if="row.summary.principal.is_disabled"
                        class="rounded bg-rose-100 px-1.5 py-0.5 text-[10px] font-semibold text-rose-800"
                      >
                        {{ t('access.disabledBadge') }}
                      </span>
                      <span
                        v-if="(row.summary.assumable_roles?.length ?? 0) > 0"
                        data-testid="assumable-roles-badge"
                        class="rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-900"
                      >
                        {{ t('access.assumableRolesBadge', { roles: (row.summary.assumable_roles ?? []).join(', ') }) }}
                      </span>
                    </div>
                    <p
                      v-if="activeListMode === 'roles'"
                      class="mt-1 text-[10px] leading-snug text-slate-500"
                    >
                      {{
                        describeRoleMeaning(
                          row.summary.principal.name,
                          t,
                          report?.engine,
                          row.originKind === 'server_role' ? 'server' : 'database'
                        ) ??
                        t('access.customRoleSummary', {
                          perms: row.summary.permission_count,
                          routines: row.summary.routine_count,
                        })
                      }}
                    </p>
                  </td>

                  <td class="px-3 py-2.5 align-top">
                    <template v-if="activeListMode === 'roles'">
                      <div class="space-y-0.5">
                        <span
                          class="inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-semibold"
                          :class="(row.summary.member_count ?? 0) > 0 ? 'bg-slate-100 text-tejon-navy' : 'bg-slate-50 text-slate-400'"
                        >
                          <Users class="h-3 w-3" />
                          {{
                            (row.summary.member_count ?? 0) > 0
                              ? t('access.membersCount', { count: row.summary.member_count ?? 0 })
                              : t('access.noMembers')
                          }}
                        </span>
                        <div v-if="row.summary.custody?.assigned_to" class="text-[10px] text-slate-500">
                          {{ row.summary.custody.assigned_to }}
                        </div>
                      </div>
                    </template>
                    <template v-else>
                      <div v-if="row.summary.custody?.assigned_to" class="space-y-0.5">
                        <div class="font-medium text-slate-800">{{ row.summary.custody.assigned_to }}</div>
                        <div v-if="row.summary.custody.owner_area || row.summary.custody.ticket_ref" class="text-[10px] text-slate-500">
                          {{ [row.summary.custody.owner_area, row.summary.custody.ticket_ref].filter(Boolean).join(' · ') }}
                        </div>
                      </div>
                      <span
                        v-else
                        class="inline-block whitespace-nowrap rounded-full border border-dashed border-slate-300 px-2 py-0.5 text-[10px] text-slate-500"
                      >
                        {{ t('access.unassignedBadge') }}
                      </span>
                    </template>
                  </td>

                  <td class="px-3 py-2.5 align-top">
                    <span
                      class="inline-block whitespace-nowrap rounded-full border px-2 py-0.5 text-[10px] font-semibold"
                      :class="levelBadgeClass(displayedLevel(row.summary))"
                    >
                      {{ levelLabel(displayedLevel(row.summary)) }}
                    </span>
                  </td>

                  <td class="max-w-[11rem] break-words px-3 py-2.5 align-top text-[11px] text-slate-600">
                    <span v-if="row.summary.databases.length > 0">
                      {{ row.summary.databases.slice(0, 2).join(', ') }}<span v-if="row.summary.databases.length > 2" class="font-semibold text-tejon-navy"> +{{ row.summary.databases.length - 2 }}</span>
                    </span>
                    <span v-else class="text-slate-400">—</span>
                  </td>

                  <td class="whitespace-nowrap px-3 py-2.5 align-top text-right font-mono text-[11px] text-slate-700">
                    <span :title="t('access.tabRoutines', { count: row.summary.routine_count })">{{ row.summary.routine_count }} SP</span>
                    <span class="mx-1 text-slate-300">/</span>
                    <span :title="t('access.tabObjects', { count: row.summary.object_count })">{{ row.summary.object_count }} obj</span>
                  </td>
                </tr>
              </tbody>
            </table>
            <button
              v-if="filteredRows.length > visibleRows.length"
              type="button"
              data-testid="access-show-more"
              class="w-full border-t border-slate-200 bg-slate-50 px-3 py-2 text-xs font-semibold text-tejon-navy hover:bg-slate-100"
              @click="accountLimit += ACCOUNT_PAGE"
            >
              {{ t('access.showMore', { count: Math.min(ACCOUNT_PAGE, filteredRows.length - visibleRows.length) }) }}
            </button>
          </div>
        </div>

        <!-- Right: Account Detail & Custody Panel -->
        <div class="min-w-0 rounded-xl border border-slate-200 bg-white p-4 shadow-sm lg:col-span-5 lg:max-h-[620px] lg:overflow-y-auto">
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
                <h3 class="break-all font-mono text-base font-bold text-tejon-navy">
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
              <p data-testid="access-detail-identity" class="mt-1 text-[11px] text-slate-600">
                {{ detailIdentityText }}
              </p>
              <p v-if="detail.account.inherited_roles.length > 0" class="mt-0.5 text-[11px] text-slate-500">
                {{ t('access.colRoles') }}: {{ detail.account.inherited_roles.join(', ') }}
              </p>
              <div
                v-if="detail.account.login_blocked"
                data-testid="access-no-login-notice"
                class="mt-2 rounded-lg border border-rose-200 bg-rose-50 px-2.5 py-1.5 text-[11px] text-rose-900"
              >
                {{ t('access.noLoginNotice') }}
              </div>
              <div
                v-if="(detail.account.assumable_roles?.length ?? 0) > 0"
                data-testid="access-assumable-roles-notice"
                class="mt-2 rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1.5 text-[11px] text-amber-950"
              >
                {{ t('access.assumableRolesNotice', { roles: (detail.account.assumable_roles ?? []).join(', ') }) }}
              </div>
              <div
                v-if="selectedRoleMeaning"
                data-testid="access-role-meaning"
                class="mt-2 rounded-lg border border-emerald-200 bg-emerald-50/70 px-2.5 py-1.5 text-[11px] text-emerald-950"
              >
                <strong class="font-semibold">{{ t('access.roleMeaningTitle') }}:</strong>
                <span class="ml-1">{{ selectedRoleMeaning }}</span>
              </div>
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
                data-testid="access-tab-databases"
                class="rounded-lg px-2.5 py-1 text-xs font-semibold transition-colors"
                :class="activeDetailTab === 'databases' ? 'bg-tejon-navy text-white' : 'text-slate-600 hover:bg-slate-100'"
                @click="activeDetailTab = 'databases'"
              >
                {{ t('access.tabDatabases', { count: detail.database_access.length }) }}
              </button>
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

            <!-- Active detail-local DB filter chip -->
            <div
              v-if="detailDbFilter && (activeDetailTab === 'objects' || activeDetailTab === 'routines')"
              data-testid="access-detail-db-chip"
              class="flex items-center justify-between gap-2 rounded-lg border border-emerald-200 bg-emerald-50 px-2.5 py-1.5 text-[11px] font-medium text-emerald-950"
            >
              <span class="flex items-center gap-1.5 truncate">
                <Database class="h-3.5 w-3.5 shrink-0 text-tejon-emerald" />
                {{ t('access.detailDbFilterChip', { db: detailDbFilter }) }}
              </span>
              <button
                type="button"
                data-testid="access-clear-detail-db"
                class="inline-flex shrink-0 items-center gap-1 rounded border border-emerald-300 bg-white px-2 py-0.5 text-[10px] font-semibold text-emerald-900 hover:bg-emerald-100"
                @click="detailDbFilter = ''"
              >
                <X class="h-3 w-3" />
                {{ t('access.clearDetailDbFilter') }}
              </button>
            </div>

            <!-- Tab 0: Databases Breakdown (scalable for 100+ DBs) -->
            <AccessDatabaseBreakdown
              v-if="activeDetailTab === 'databases'"
              :databases="detail.database_access"
              :active-db-name="detailDbFilter"
              :level-label="levelLabel"
              :level-badge-class="levelBadgeClass"
              @select-db="handleSelectDetailDb"
            />

            <!-- Tab 1: Custody / Delivery Registry -->
            <form
              v-else-if="activeDetailTab === 'custody'"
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

              <div
                v-if="detail.account.custody_inherited"
                data-testid="custody-inherited-notice"
                class="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900"
              >
                {{ t('access.custodyInheritedNotice', { source: custodySourceLabel(detail.account) }) }}
              </div>
              <div v-if="custodyError" class="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800">
                {{ custodyError }}
              </div>
              <div v-if="custodyMessage" class="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-xs text-emerald-900">
                {{ custodyMessage }}
              </div>

              <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                <span v-if="detail.account.custody?.updated_at" class="text-[10px] text-slate-400">
                  {{ t('access.custodyUpdatedAt', { date: fmtDate(detail.account.custody.updated_at) }) }}
                </span>
                <div class="ml-auto flex items-center gap-2">
                  <button
                    v-if="detail.account.custody"
                    type="button"
                    data-testid="custody-clear-btn"
                    :disabled="savingCustody"
                    class="inline-flex items-center gap-1 rounded-lg border border-slate-300 px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                    @click="showClearCustodyConfirm = true"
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

            <!-- Tab 3: Role Members, Objects & Sessions -->
            <div v-else class="max-h-[440px] space-y-4 overflow-auto pr-1 text-xs">
              <div v-if="detail.member_principals.length > 0" class="space-y-1.5">
                <h4 class="flex items-center gap-1.5 font-bold text-slate-800">
                  <Users class="h-3.5 w-3.5 text-slate-600" />
                  {{ t('access.membersTitle') }} ({{ detail.member_principals.length }})
                </h4>
                <input
                  v-if="detail.member_principals.length > 12"
                  v-model="memberFilter"
                  type="text"
                  :placeholder="t('access.membersFilterPlaceholder')"
                  class="w-full rounded-lg border border-slate-300 px-2.5 py-1 text-xs focus:border-tejon-emerald focus:outline-none"
                />
                <div class="flex max-h-32 flex-wrap gap-1.5 overflow-auto">
                  <span
                    v-for="m in filteredMembers"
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

    <ConfirmDialog
      :open="showClearCustodyConfirm"
      :title="t('access.custodyClearConfirmTitle')"
      :message="
        detail?.account.custody_inherited
          ? t('access.custodyClearInheritedConfirmMessage', {
              name: detail.account.principal.name,
              source: custodySourceLabel(detail.account),
            })
          : t('access.custodyClearConfirmMessage', { name: detail?.account.principal.name ?? '' })
      "
      :confirm-label="t('access.custodyClearConfirmBtn')"
      :loading="savingCustody"
      variant="danger"
      @confirm="handleSaveCustody(true)"
      @cancel="showClearCustodyConfirm = false"
    />
  </section>
</template>
