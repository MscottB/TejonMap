import type { MessageKey } from '../i18n/locales/es'
import type {
  CatalogBookmarkRecord,
  PermissionRecord,
  PrincipalRecord,
  TargetAccessEntry,
} from '../types/api'
import { describeRoleMeaning } from './roleDescriptions'

export type PermissionCategory = 'deny' | 'admin' | 'write' | 'execute' | 'read' | 'basic' | 'other'

export const PERMISSION_CATEGORY_ORDER: readonly PermissionCategory[] = [
  'deny',
  'admin',
  'write',
  'execute',
  'read',
  'basic',
  'other',
]

const ADMIN_EXACT = new Set([
  'CONTROL',
  'CONTROL SERVER',
  'TAKE OWNERSHIP',
  'IMPERSONATE',
  'ALTER',
  'CREATE',
  'DROP',
  'SUPER',
  'GRANT OPTION',
  'ALL',
  'ALL PRIVILEGES',
  'ADMIN',
  'SHUTDOWN',
  'AUTHENTICATE',
  'FILE',
  'RELOAD',
  'PROXY',
  'SET_USER_ID',
  'SYSTEM_USER',
  'REPLICATION SLAVE',
  'ADMINISTER BULK OPERATIONS',
  'ADMINISTER DATABASE BULK OPERATIONS',
  'BACKUP DATABASE',
  'BACKUP LOG',
  'CONNECT ANY DATABASE',
  'EXECUTE ANY EXTERNAL SCRIPT',
  'EXTERNAL ACCESS ASSEMBLY',
  'UNSAFE ASSEMBLY',
  'CREATE USER',
])

const WRITE_EXACT = new Set([
  'INSERT',
  'UPDATE',
  'DELETE',
  'TRUNCATE',
  'REFERENCES',
  'TRIGGER',
  'INDEX',
  'LOCK TABLES',
  'EVENT',
  'WRITE',
  'MAINTAIN',
])

const READ_EXACT = new Set([
  'SELECT',
  'SELECT ALL USER SECURABLES',
  'UNMASK',
  'REPLICATION CLIENT',
  'REPLICA MONITOR',
  'VIEW DEFINITION',
  'VIEW ANY DEFINITION',
  'VIEW SERVER STATE',
  'VIEW DATABASE STATE',
  'SHOWPLAN',
  'SHOW DATABASES',
  'SHOW VIEW',
  'SHOW ROUTINE',
  'SHOW_ROUTINE',
  'PROCESS',
  'READ',
])

const BASIC_EXACT = new Set([
  'CONNECT',
  'CONNECT SQL',
  'USAGE',
  'TEMPORARY',
  'TEMP',
])

/** True when principal_type represents a Role (never PostgreSQL LOGIN_ROLE which signs in). */
export function isRolePrincipalType(principalType: string): boolean {
  const up = (principalType || '').trim().toUpperCase()
  return up.includes('ROLE') && !up.includes('LOGIN')
}

/** Classify any SQL permission + state into a human-friendly access category. */
export function classifyPermissionCategory(state: string, permissionName: string): PermissionCategory {
  const st = (state || '').trim().toUpperCase()
  if (st.includes('DENY')) return 'deny'

  const perm = (permissionName || '').trim().toUpperCase()
  if (
    ADMIN_EXACT.has(perm) ||
    perm.startsWith('ALTER ') ||
    perm.startsWith('CREATE ') ||
    perm.startsWith('CONTROL ') ||
    perm.startsWith('DROP ') ||
    perm.startsWith('IMPERSONATE ') ||
    perm.startsWith('AUTHENTICATE ') ||
    perm.startsWith('GRANT ANY ') ||
    perm.endsWith('_ADMIN')
  ) {
    return 'admin'
  }
  if (WRITE_EXACT.has(perm)) return 'write'
  if (perm === 'EXECUTE' || perm === 'EXEC') return 'execute'
  if (READ_EXACT.has(perm) || perm.startsWith('VIEW ')) return 'read'
  if (BASIC_EXACT.has(perm)) return 'basic'
  return 'other'
}

export interface PermissionCategoryStyle {
  borderClass: string
  headerClass: string
  badgeClass: string
  titleKey: MessageKey
  meaningKey: MessageKey
}

export function permissionCategoryStyle(cat: PermissionCategory): PermissionCategoryStyle {
  switch (cat) {
    case 'deny':
      return {
        borderClass: 'border-rose-200',
        headerClass: 'bg-rose-50/80 text-rose-950',
        badgeClass: 'bg-rose-100 text-rose-900',
        titleKey: 'permissions.cat.deny.title',
        meaningKey: 'permissions.cat.deny.meaning',
      }
    case 'admin':
      return {
        borderClass: 'border-orange-200',
        headerClass: 'bg-orange-50/80 text-orange-950',
        badgeClass: 'bg-orange-100 text-orange-900',
        titleKey: 'permissions.cat.admin.title',
        meaningKey: 'permissions.cat.admin.meaning',
      }
    case 'write':
      return {
        borderClass: 'border-amber-200',
        headerClass: 'bg-amber-50/80 text-amber-950',
        badgeClass: 'bg-amber-100 text-amber-900',
        titleKey: 'permissions.cat.write.title',
        meaningKey: 'permissions.cat.write.meaning',
      }
    case 'execute':
      return {
        borderClass: 'border-indigo-200',
        headerClass: 'bg-indigo-50/80 text-indigo-950',
        badgeClass: 'bg-indigo-100 text-indigo-900',
        titleKey: 'permissions.cat.execute.title',
        meaningKey: 'permissions.cat.execute.meaning',
      }
    case 'read':
      return {
        borderClass: 'border-emerald-200',
        headerClass: 'bg-emerald-50/80 text-emerald-950',
        badgeClass: 'bg-emerald-100 text-emerald-900',
        titleKey: 'permissions.cat.read.title',
        meaningKey: 'permissions.cat.read.meaning',
      }
    case 'basic':
      return {
        borderClass: 'border-slate-200',
        headerClass: 'bg-slate-50 text-slate-900',
        badgeClass: 'bg-slate-200 text-slate-800',
        titleKey: 'permissions.cat.basic.title',
        meaningKey: 'permissions.cat.basic.meaning',
      }
    default:
      return {
        borderClass: 'border-amber-200',
        headerClass: 'bg-amber-50/70 text-amber-950',
        badgeClass: 'bg-amber-100 text-amber-900',
        titleKey: 'permissions.cat.other.title',
        meaningKey: 'permissions.cat.other.meaning',
      }
  }
}

export interface PermissionCategoryGroup {
  category: PermissionCategory
  permissions: PermissionRecord[]
}

export function groupPermissionsByCategory(perms: PermissionRecord[]): PermissionCategoryGroup[] {
  const buckets = new Map<PermissionCategory, PermissionRecord[]>()
  for (const p of perms) {
    const cat = classifyPermissionCategory(p.state, p.permission_name)
    let arr = buckets.get(cat)
    if (!arr) {
      arr = []
      buckets.set(cat, arr)
    }
    arr.push(p)
  }
  const out: PermissionCategoryGroup[] = []
  for (const cat of PERMISSION_CATEGORY_ORDER) {
    const list = buckets.get(cat)
    if (list && list.length > 0) {
      out.push({ category: cat, permissions: list })
    }
  }
  return out
}

export interface ConsolidatedTargetPrincipal {
  principal: PrincipalRecord
  isRole: boolean
  permissions: Array<{ state: string; name: string }>
  viaRoles: string[]
  targets: string[]
  roleMeaning: string | null
}

export interface TargetAccessCategoryGroup {
  category: PermissionCategory
  accounts: ConsolidatedTargetPrincipal[]
  roles: ConsolidatedTargetPrincipal[]
  totalPrincipals: number
}

const nameCollator = new Intl.Collator(undefined, { sensitivity: 'base', numeric: true })

export function groupTargetAccessByCategory(
  entries: TargetAccessEntry[],
  t: (key: MessageKey) => string,
  engine?: string
): TargetAccessCategoryGroup[] {
  const byCat = new Map<
    PermissionCategory,
    Map<
      string,
      {
        principal: PrincipalRecord
        isRole: boolean
        permKeys: Set<string>
        permissions: Array<{ state: string; name: string }>
        viaRoles: Set<string>
        targets: Set<string>
      }
    >
  >()

  for (const entry of entries) {
    const cat = classifyPermissionCategory(entry.permission.state, entry.permission.permission_name)
    let prinMap = byCat.get(cat)
    if (!prinMap) {
      prinMap = new Map()
      byCat.set(cat, prinMap)
    }
    const pid = entry.principal.id || `${entry.principal.name}|${entry.principal.principal_type}`
    let acc = prinMap.get(pid)
    if (!acc) {
      acc = {
        principal: entry.principal,
        isRole: isRolePrincipalType(entry.principal.principal_type),
        permKeys: new Set(),
        permissions: [],
        viaRoles: new Set(),
        targets: new Set(),
      }
      prinMap.set(pid, acc)
    }
    const pKey = `${entry.permission.state.toUpperCase()}|${entry.permission.permission_name.toUpperCase()}`
    if (!acc.permKeys.has(pKey)) {
      acc.permKeys.add(pKey)
      acc.permissions.push({
        state: entry.permission.state,
        name: entry.permission.permission_name,
      })
    }
    if (entry.via_role) acc.viaRoles.add(entry.via_role)
    const target = entry.permission.object_name || entry.permission.scope_type
    if (target) acc.targets.add(target)
  }

  const out: TargetAccessCategoryGroup[] = []
  for (const cat of PERMISSION_CATEGORY_ORDER) {
    const prinMap = byCat.get(cat)
    if (!prinMap || prinMap.size === 0) continue
    const accounts: ConsolidatedTargetPrincipal[] = []
    const roles: ConsolidatedTargetPrincipal[] = []
    for (const item of prinMap.values()) {
      const row: ConsolidatedTargetPrincipal = {
        principal: item.principal,
        isRole: item.isRole,
        permissions: item.permissions,
        viaRoles: [...item.viaRoles].sort(nameCollator.compare),
        targets: [...item.targets].sort(nameCollator.compare),
        roleMeaning: item.isRole
          ? describeRoleMeaning(
              item.principal.name,
              t,
              engine,
              item.principal.database_id ? 'database' : 'server'
            )
          : null,
      }
      if (item.isRole) roles.push(row)
      else accounts.push(row)
    }
    accounts.sort((a, b) => nameCollator.compare(a.principal.name, b.principal.name))
    roles.sort((a, b) => nameCollator.compare(a.principal.name, b.principal.name))
    out.push({
      category: cat,
      accounts,
      roles,
      totalPrincipals: accounts.length + roles.length,
    })
  }
  return out
}

export interface BookmarkFolder {
  key: string
  name: string
  isUngrouped: boolean
  items: CatalogBookmarkRecord[]
}

export function groupBookmarksByFolder(bookmarks: CatalogBookmarkRecord[]): {
  folders: BookmarkFolder[]
  groupNames: string[]
} {
  const named = new Map<string, BookmarkFolder>()
  const ungrouped: CatalogBookmarkRecord[] = []

  for (const item of bookmarks) {
    const raw = (item.group_name || '').trim()
    if (!raw) {
      ungrouped.push(item)
      continue
    }
    const key = raw.toLowerCase()
    let folder = named.get(key)
    if (!folder) {
      folder = { key, name: raw, isUngrouped: false, items: [] }
      named.set(key, folder)
    }
    folder.items.push(item)
  }

  const folders = [...named.values()].sort((a, b) => nameCollator.compare(a.name, b.name))
  const groupNames = folders.map((f) => f.name)

  if (ungrouped.length > 0) {
    folders.push({
      key: '__ungrouped__',
      name: '',
      isUngrouped: true,
      items: ungrouped,
    })
  }

  return { folders, groupNames }
}
