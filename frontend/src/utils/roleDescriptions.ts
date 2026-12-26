import type { MessageKey } from '../i18n/locales/es'
import type { AccessAccountSummary } from '../types/api'

const MSSQL_SERVER_ROLE_KEYS = new Map<string, MessageKey>([
  ['sysadmin', 'access.roleMeaning.sysadmin'],
  ['serveradmin', 'access.roleMeaning.serveradmin'],
  ['securityadmin', 'access.roleMeaning.securityadmin'],
  ['processadmin', 'access.roleMeaning.processadmin'],
  ['setupadmin', 'access.roleMeaning.setupadmin'],
  ['diskadmin', 'access.roleMeaning.diskadmin'],
  ['dbcreator', 'access.roleMeaning.dbcreator'],
  ['bulkadmin', 'access.roleMeaning.bulkadmin'],
  ['public', 'access.roleMeaning.public'],
])

const MSSQL_DB_ROLE_KEYS = new Map<string, MessageKey>([
  ['db_owner', 'access.roleMeaning.db_owner'],
  ['db_datareader', 'access.roleMeaning.db_datareader'],
  ['db_datawriter', 'access.roleMeaning.db_datawriter'],
  ['db_ddladmin', 'access.roleMeaning.db_ddladmin'],
  ['db_securityadmin', 'access.roleMeaning.db_securityadmin'],
  ['db_accessadmin', 'access.roleMeaning.db_accessadmin'],
  ['db_backupoperator', 'access.roleMeaning.db_backupoperator'],
  ['db_denydatareader', 'access.roleMeaning.db_denydatareader'],
  ['db_denydatawriter', 'access.roleMeaning.db_denydatawriter'],
  ['public', 'access.roleMeaning.public'],
])

const POSTGRES_ROLE_KEYS = new Map<string, MessageKey>([
  ['public', 'access.roleMeaning.public'],
  ['pg_read_all_data', 'access.roleMeaning.pg_read_all_data'],
  ['pg_write_all_data', 'access.roleMeaning.pg_write_all_data'],
  ['pg_monitor', 'access.roleMeaning.pg_monitor'],
  ['pg_read_all_stats', 'access.roleMeaning.pg_read_all_stats'],
  ['pg_read_all_settings', 'access.roleMeaning.pg_read_all_settings'],
  ['pg_stat_scan_tables', 'access.roleMeaning.pg_stat_scan_tables'],
  ['pg_execute_server_program', 'access.roleMeaning.pg_execute_server_program'],
  ['pg_signal_backend', 'access.roleMeaning.pg_signal_backend'],
  ['rds_superuser', 'access.roleMeaning.rds_superuser'],
  ['cloudsqlsuperuser', 'access.roleMeaning.cloudsqlsuperuser'],
])

const ALL_ROLE_MEANING_KEYS = new Map<string, MessageKey>([
  ...MSSQL_SERVER_ROLE_KEYS,
  ...MSSQL_DB_ROLE_KEYS,
  ...POSTGRES_ROLE_KEYS,
])

const nameCollator = new Intl.Collator(undefined, { sensitivity: 'base', numeric: true })

const LEVEL_RANK = new Map<string, number>([
  ['admin', 0],
  ['write', 1],
  ['execute', 2],
  ['read', 3],
  ['no_login', 4],
  ['deny_only', 5],
  ['none', 6],
])

export function accessLevelRank(level: string): number {
  return LEVEL_RANK.get(level) ?? 6
}

/** Resolve the effective access level for an account, scoped to dbFilter when provided. */
export function effectiveAccountAccessLevel(acc: AccessAccountSummary, dbFilter?: string): string {
  const db = (dbFilter || '').trim()
  if (!db) return acc.access_level
  if (acc.access_level === 'no_login' || acc.login_blocked) return 'no_login'
  if (acc.database_levels !== undefined) {
    if (Object.prototype.hasOwnProperty.call(acc.database_levels, db)) {
      return acc.database_levels[db] || 'none'
    }
    const dbLower = db.toLowerCase()
    for (const [k, v] of Object.entries(acc.database_levels)) {
      if (k.toLowerCase() === dbLower) return v || 'none'
    }
    return 'none'
  }
  return acc.access_level
}

/** True when a scanned principal is a Role (never a PostgreSQL LOGIN_ROLE that signs in). */
export function isRoleSummary(acc: AccessAccountSummary): boolean {
  if (typeof acc.is_role === 'boolean') return acc.is_role
  const up = (acc.principal.principal_type || '').trim().toUpperCase()
  return up.includes('ROLE') && !up.includes('LOGIN')
}

/** True when a non-role principal is a server-level login (signs in at instance level). */
export function isServerLoginSummary(acc: AccessAccountSummary): boolean {
  if (isRoleSummary(acc)) return false
  return !acc.database_name && !acc.principal.database_id
}

export type RoleScopeKind = 'server' | 'database' | ''

/** Localized plain-language explanation for well-known built-in/fixed roles; null for custom roles. */
export function describeRoleMeaning(
  roleName: string,
  t: (key: MessageKey) => string,
  engine?: string,
  scope?: RoleScopeKind
): string | null {
  const norm = (roleName || '').trim().toLowerCase()
  if (!norm) return null
  const eng = (engine || '').trim().toLowerCase()
  let key: MessageKey | undefined
  if (eng === 'mssql') {
    if (scope === 'server') {
      key = MSSQL_SERVER_ROLE_KEYS.get(norm)
    } else if (scope === 'database') {
      key = MSSQL_DB_ROLE_KEYS.get(norm)
    } else {
      key = MSSQL_SERVER_ROLE_KEYS.get(norm) ?? MSSQL_DB_ROLE_KEYS.get(norm)
    }
  } else if (eng === 'postgres' || eng === 'postgresql') {
    key = POSTGRES_ROLE_KEYS.get(norm)
  } else if (eng === 'mysql' || eng === 'mariadb') {
    key = undefined
  } else {
    key = ALL_ROLE_MEANING_KEYS.get(norm)
  }
  return key ? t(key) : null
}

function extractPrincipalSID(metadataJson?: string): string {
  const raw = (metadataJson || '').trim()
  if (!raw) return ''
  try {
    const parsed = JSON.parse(raw) as { sid?: unknown }
    return typeof parsed?.sid === 'string' ? parsed.sid.trim().toLowerCase() : ''
  } catch {
    return ''
  }
}

function hasCustodyContent(c: AccessAccountSummary['custody']): boolean {
  if (!c) return false
  return Boolean(
    c.assigned_to?.trim() ||
      c.owner_area?.trim() ||
      c.ticket_ref?.trim() ||
      c.granted_at?.trim() ||
      c.purpose?.trim() ||
      c.notes?.trim()
  )
}

export type PrincipalOriginKind = 'server_login' | 'db_user' | 'server_role' | 'db_role'

export interface UnifiedAccessRow {
  summary: AccessAccountSummary
  mergedIds: string[]
  mergedCount: number
  originKind: PrincipalOriginKind
  linkedToLogin: boolean
}

export interface UnifyAccessResult {
  rows: UnifiedAccessRow[]
  foldedCount: number
}

function originOf(acc: AccessAccountSummary): PrincipalOriginKind {
  if (isRoleSummary(acc)) {
    return !acc.database_name && !acc.principal.database_id ? 'server_role' : 'db_role'
  }
  return isServerLoginSummary(acc) ? 'server_login' : 'db_user'
}

function mergeGroup(items: AccessAccountSummary[]): UnifiedAccessRow {
  const first = items[0]!
  if (items.length === 1) {
    return {
      summary: first,
      mergedIds: [first.principal.id],
      mergedCount: 1,
      originKind: originOf(first),
      linkedToLogin: Boolean(first.linked_login_id),
    }
  }

  let bestLevel = first.access_level
  let bestRank = accessLevelRank(bestLevel)
  const dbSet = new Set<string>()
  const roleSet = new Set<string>()
  const appSet = new Set<string>()
  const assumableSet = new Set<string>()
  const mergedDBLevels = new Map<string, string>()
  let routineCount = 0
  let objectCount = 0
  let permissionCount = 0
  let denyCount = 0
  let sessionCount = 0
  let memberCount = 0
  let allSystem = true
  let allDisabled = true
  let allBlocked = Boolean(first.login_blocked)
  let anyHasDBLevels = false
  let anySuper = Boolean(first.principal.is_superuser_or_sysadmin)
  let custody = hasCustodyContent(first.custody) ? first.custody! : null
  let custodyInherited = first.custody_inherited
  let custodySourceKey = first.custody_source_key
  let custodySourceDB = first.custody_source_database
  let custodySourcePrincipal = first.custody_source_principal
  const mergedIds: string[] = []

  const recordDBLevel = (dbName: string, level: string) => {
    if (!dbName || !level || level === 'none') return
    const prev = mergedDBLevels.get(dbName)
    if (!prev || accessLevelRank(level) < accessLevelRank(prev)) {
      mergedDBLevels.set(dbName, level)
    }
  }

  for (const item of items) {
    mergedIds.push(item.principal.id)
    const r = accessLevelRank(item.access_level)
    if (r < bestRank) {
      bestRank = r
      bestLevel = item.access_level
    }
    if (item.database_name) dbSet.add(item.database_name)
    for (const d of item.databases) {
      if (d) dbSet.add(d)
    }
    if (item.database_levels !== undefined) {
      anyHasDBLevels = true
      for (const [dbName, lv] of Object.entries(item.database_levels)) {
        recordDBLevel(dbName, lv)
      }
    } else if (item.database_name) {
      recordDBLevel(item.database_name, item.access_level)
    }
    for (const rl of item.inherited_roles) {
      if (rl) roleSet.add(rl)
    }
    for (const ar of item.assumable_roles ?? []) {
      if (ar) assumableSet.add(ar)
    }
    for (const app of item.observed_apps) {
      if (app) appSet.add(app)
    }
    routineCount += item.routine_count
    objectCount += item.object_count
    permissionCount += item.permission_count
    denyCount += item.deny_count ?? 0
    if (item.active_session_count > sessionCount) {
      sessionCount = item.active_session_count
    }
    memberCount += item.member_count ?? 0
    if (!item.is_system) allSystem = false
    if (!item.principal.is_disabled) allDisabled = false
    if (!item.login_blocked) allBlocked = false
    if (item.principal.is_superuser_or_sysadmin) anySuper = true
    if (!hasCustodyContent(custody) && hasCustodyContent(item.custody)) {
      custody = item.custody!
      custodyInherited = item.custody_inherited
      custodySourceKey = item.custody_source_key
      custodySourceDB = item.custody_source_database
      custodySourcePrincipal = item.custody_source_principal
    }
  }

  const databaseLevelsObj: Record<string, string> | undefined =
    anyHasDBLevels || mergedDBLevels.size > 0
      ? Object.fromEntries(mergedDBLevels.entries())
      : undefined

  const mergedSummary: AccessAccountSummary = {
    ...first,
    principal: {
      ...first.principal,
      is_superuser_or_sysadmin: anySuper,
      is_disabled: allDisabled,
    },
    database_name: '',
    is_system: allSystem,
    login_blocked: allBlocked || undefined,
    assumable_roles: assumableSet.size > 0 ? [...assumableSet].sort(nameCollator.compare) : undefined,
    access_level: bestLevel,
    database_levels: databaseLevelsObj,
    databases: [...dbSet].sort(nameCollator.compare),
    inherited_roles: [...roleSet].sort(nameCollator.compare),
    observed_apps: [...appSet].sort(nameCollator.compare),
    routine_count: routineCount,
    object_count: objectCount,
    permission_count: permissionCount,
    deny_count: denyCount,
    active_session_count: sessionCount,
    member_count: memberCount || undefined,
    custody,
    custody_inherited: custodyInherited,
    custody_source_key: custodySourceKey,
    custody_source_database: custodySourceDB,
    custody_source_principal: custodySourcePrincipal,
  }

  return {
    summary: mergedSummary,
    mergedIds,
    mergedCount: items.length,
    originKind: originOf(first),
    linkedToLogin: false,
  }
}

/**
 * Partition scanned principals into Accounts vs Roles, and optionally unify:
 * - MSSQL DB users that already belong to a Server Login of the same name
 * - Identical DB-only users repeated across multiple databases (no server login)
 * - Identical database roles repeated across multiple databases
 */
export function unifyAccessPrincipals(
  accounts: AccessAccountSummary[],
  mode: 'accounts' | 'roles',
  unify: boolean,
  engine?: string
): UnifyAccessResult {
  const partitioned = accounts.filter((acc) =>
    mode === 'roles' ? isRoleSummary(acc) : !isRoleSummary(acc)
  )

  if (!unify) {
    return {
      rows: partitioned.map((acc) => ({
        summary: acc,
        mergedIds: [acc.principal.id],
        mergedCount: 1,
        originKind: originOf(acc),
        linkedToLogin: Boolean(acc.linked_login_id),
      })),
      foldedCount: 0,
    }
  }

  const caseInsensitive = (engine || '').trim().toLowerCase() === 'mssql' || !engine
  const groupKeyOf = (acc: AccessAccountSummary, scopePrefix = ''): string => {
    const trimmed = acc.principal.name.trim()
    const nameKey = caseInsensitive ? trimmed.toLowerCase() : trimmed
    const typeKey = (acc.principal.principal_type || '').trim().toUpperCase()
    const sidKey = extractPrincipalSID(acc.principal.metadata_json)
    return `${scopePrefix}\u0000${nameKey}\u0000${typeKey}\u0000${sidKey}`
  }

  let foldedCount = 0

  if (mode === 'accounts') {
    // N1: fold DB users ONLY by verified linked_login_id (never by name match!).
    const serverLoginIds = new Set<string>()
    for (const acc of partitioned) {
      if (isServerLoginSummary(acc)) {
        serverLoginIds.add(acc.principal.id)
      }
    }

    const rows: UnifiedAccessRow[] = []
    const dbOnlyGroups = new Map<string, AccessAccountSummary[]>()
    const dbOnlyOrder: string[] = []

    for (const acc of partitioned) {
      if (isServerLoginSummary(acc)) {
        rows.push({
          summary: acc,
          mergedIds: [acc.principal.id],
          mergedCount: 1,
          originKind: 'server_login',
          linkedToLogin: false,
        })
        continue
      }

      if (acc.linked_login_id && serverLoginIds.has(acc.linked_login_id)) {
        foldedCount++
        continue
      }

      const key = groupKeyOf(acc)
      let group = dbOnlyGroups.get(key)
      if (!group) {
        group = []
        dbOnlyGroups.set(key, group)
        dbOnlyOrder.push(key)
      }
      group.push(acc)
    }

    for (const key of dbOnlyOrder) {
      const group = dbOnlyGroups.get(key)!
      if (group.length > 1) foldedCount += group.length - 1
      rows.push(mergeGroup(group))
    }

    return { rows, foldedCount }
  }

  // Roles mode: group identical roles within the same scope, type, and SID (case-sensitive outside SQL Server).
  const roleGroups = new Map<string, AccessAccountSummary[]>()
  const roleOrder: string[] = []

  for (const acc of partitioned) {
    const scope = !acc.database_name && !acc.principal.database_id ? 'server' : 'db'
    const key = groupKeyOf(acc, scope)
    let group = roleGroups.get(key)
    if (!group) {
      group = []
      roleGroups.set(key, group)
      roleOrder.push(key)
    }
    group.push(acc)
  }

  const rows: UnifiedAccessRow[] = []
  for (const key of roleOrder) {
    const group = roleGroups.get(key)!
    if (group.length > 1) foldedCount += group.length - 1
    rows.push(mergeGroup(group))
  }

  return { rows, foldedCount }
}
