import type { MessageKey } from '../i18n/locales/es'
import type { AccessAccountSummary } from '../types/api'

const ROLE_MEANING_KEYS: Record<string, MessageKey> = {
  sysadmin: 'access.roleMeaning.sysadmin',
  serveradmin: 'access.roleMeaning.serveradmin',
  securityadmin: 'access.roleMeaning.securityadmin',
  processadmin: 'access.roleMeaning.processadmin',
  setupadmin: 'access.roleMeaning.setupadmin',
  diskadmin: 'access.roleMeaning.diskadmin',
  dbcreator: 'access.roleMeaning.dbcreator',
  bulkadmin: 'access.roleMeaning.bulkadmin',
  db_owner: 'access.roleMeaning.db_owner',
  db_datareader: 'access.roleMeaning.db_datareader',
  db_datawriter: 'access.roleMeaning.db_datawriter',
  db_ddladmin: 'access.roleMeaning.db_ddladmin',
  db_securityadmin: 'access.roleMeaning.db_securityadmin',
  db_accessadmin: 'access.roleMeaning.db_accessadmin',
  db_backupoperator: 'access.roleMeaning.db_backupoperator',
  db_denydatareader: 'access.roleMeaning.db_denydatareader',
  db_denydatawriter: 'access.roleMeaning.db_denydatawriter',
  public: 'access.roleMeaning.public',
  pg_read_all_data: 'access.roleMeaning.pg_read_all_data',
  pg_write_all_data: 'access.roleMeaning.pg_write_all_data',
  pg_monitor: 'access.roleMeaning.pg_monitor',
  pg_read_all_stats: 'access.roleMeaning.pg_read_all_stats',
  pg_read_all_settings: 'access.roleMeaning.pg_read_all_settings',
  pg_stat_scan_tables: 'access.roleMeaning.pg_stat_scan_tables',
  pg_execute_server_program: 'access.roleMeaning.pg_execute_server_program',
  pg_signal_backend: 'access.roleMeaning.pg_signal_backend',
  rds_superuser: 'access.roleMeaning.rds_superuser',
  cloudsqlsuperuser: 'access.roleMeaning.cloudsqlsuperuser',
}

const nameCollator = new Intl.Collator(undefined, { sensitivity: 'base', numeric: true })

const LEVEL_RANK: Record<string, number> = {
  admin: 0,
  write: 1,
  execute: 2,
  read: 3,
  deny_only: 4,
  none: 5,
}

export function accessLevelRank(level: string): number {
  return LEVEL_RANK[level] ?? 5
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

/** Localized plain-language explanation for well-known built-in/fixed roles; null for custom roles. */
export function describeRoleMeaning(
  roleName: string,
  t: (key: MessageKey) => string
): string | null {
  const key = ROLE_MEANING_KEYS[(roleName || '').trim().toLowerCase()]
  return key ? t(key) : null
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
  let routineCount = 0
  let objectCount = 0
  let permissionCount = 0
  let sessionCount = 0
  let memberCount = 0
  let allSystem = true
  let allDisabled = true
  let custody = first.custody ?? null
  const mergedIds: string[] = []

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
    for (const rl of item.inherited_roles) {
      if (rl) roleSet.add(rl)
    }
    for (const app of item.observed_apps) {
      if (app) appSet.add(app)
    }
    routineCount += item.routine_count
    objectCount += item.object_count
    permissionCount += item.permission_count
    if (item.active_session_count > sessionCount) {
      sessionCount = item.active_session_count
    }
    memberCount += item.member_count ?? 0
    if (!item.is_system) allSystem = false
    if (!item.principal.is_disabled) allDisabled = false
    if (!custody?.assigned_to?.trim() && item.custody?.assigned_to?.trim()) {
      custody = item.custody
    }
  }

  const mergedSummary: AccessAccountSummary = {
    ...first,
    principal: {
      ...first.principal,
      is_disabled: allDisabled,
    },
    database_name: '',
    is_system: allSystem,
    access_level: bestLevel,
    databases: [...dbSet].sort(nameCollator.compare),
    inherited_roles: [...roleSet].sort(nameCollator.compare),
    observed_apps: [...appSet].sort(nameCollator.compare),
    routine_count: routineCount,
    object_count: objectCount,
    permission_count: permissionCount,
    active_session_count: sessionCount,
    member_count: memberCount || undefined,
    custody,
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
  unify: boolean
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

  let foldedCount = 0

  if (mode === 'accounts') {
    const serverLoginNames = new Set<string>()
    for (const acc of partitioned) {
      if (isServerLoginSummary(acc)) {
        serverLoginNames.add(acc.principal.name.trim().toLowerCase())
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

      const lowerName = acc.principal.name.trim().toLowerCase()
      if (acc.linked_login_id || serverLoginNames.has(lowerName)) {
        foldedCount++
        continue
      }

      let group = dbOnlyGroups.get(lowerName)
      if (!group) {
        group = []
        dbOnlyGroups.set(lowerName, group)
        dbOnlyOrder.push(lowerName)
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

  // Roles mode: group identical role names within the same scope (server vs database).
  const roleGroups = new Map<string, AccessAccountSummary[]>()
  const roleOrder: string[] = []

  for (const acc of partitioned) {
    const scope = !acc.database_name && !acc.principal.database_id ? 'server' : 'db'
    const key = `${scope}|${acc.principal.name.trim().toLowerCase()}`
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
