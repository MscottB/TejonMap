export type DatabaseStatus =
  | 'active'
  | 'testing'
  | 'backup'
  | 'unused'
  | 'deprecated'
  | 'decommissioned'

export const DATABASE_STATUSES: readonly DatabaseStatus[] = [
  'active',
  'testing',
  'backup',
  'unused',
  'deprecated',
  'decommissioned',
]

export const DB_STATUS_PREFIX = 'db_status:'

export function isDatabaseStatus(raw?: string): raw is DatabaseStatus {
  if (!raw) return false
  return DATABASE_STATUSES.includes(raw.trim().toLowerCase() as DatabaseStatus)
}

export function extractDatabaseStatus(tags?: string[]): DatabaseStatus | '' {
  for (const raw of tags ?? []) {
    const clean = raw.trim().toLowerCase()
    if (!clean.startsWith(DB_STATUS_PREFIX)) continue
    const status = clean.slice(DB_STATUS_PREFIX.length)
    if (isDatabaseStatus(status)) return status
  }
  return ''
}

export function stripDatabaseStatusTags(tags?: string[]): string[] {
  return (tags ?? []).filter((raw) => {
    const clean = raw.trim().toLowerCase()
    return !clean.startsWith(DB_STATUS_PREFIX)
  })
}

export function applyDatabaseStatusTag(tags: string[], next: DatabaseStatus | ''): string[] {
  const base = stripDatabaseStatusTags(tags)
  if (!next) return base
  return [`${DB_STATUS_PREFIX}${next}`, ...base]
}

export function dbStatusBilingualTerms(status: DatabaseStatus | ''): string {
  switch (status) {
    case 'active':
      return 'active activa produccion operativa'
    case 'testing':
      return 'testing pruebas qa desa desarrollo'
    case 'backup':
      return 'backup respaldo copia'
    case 'unused':
      return 'unused sin uso inactiva no se usa'
    case 'deprecated':
      return 'deprecated obsoleta retiro'
    case 'decommissioned':
      return 'decommissioned dada de baja no sirve baja retirada'
    default:
      return ''
  }
}

export function dbStatusBadgeClass(status: DatabaseStatus): string {
  switch (status) {
    case 'active':
      return 'border-emerald-300 bg-emerald-50 text-emerald-900'
    case 'testing':
      return 'border-sky-300 bg-sky-50 text-sky-900'
    case 'backup':
      return 'border-indigo-300 bg-indigo-50 text-indigo-900'
    case 'unused':
      return 'border-amber-300 bg-amber-50 text-amber-950'
    case 'deprecated':
      return 'border-orange-300 bg-orange-50 text-orange-950'
    case 'decommissioned':
      return 'border-rose-300 bg-rose-50 text-rose-900'
  }
}

export function dbStatusPillClass(status: DatabaseStatus, active: boolean): string {
  if (!active) {
    return 'border-slate-300 bg-white text-slate-700 hover:bg-slate-100'
  }
  switch (status) {
    case 'active':
      return 'border-emerald-400 bg-emerald-100 text-emerald-950'
    case 'testing':
      return 'border-sky-400 bg-sky-100 text-sky-950'
    case 'backup':
      return 'border-indigo-400 bg-indigo-100 text-indigo-950'
    case 'unused':
      return 'border-amber-400 bg-amber-100 text-amber-950'
    case 'deprecated':
      return 'border-orange-400 bg-orange-100 text-orange-950'
    case 'decommissioned':
      return 'border-rose-400 bg-rose-100 text-rose-950'
  }
}

export function dbStatusDotClass(status: DatabaseStatus): string {
  switch (status) {
    case 'active':
      return 'bg-emerald-600'
    case 'testing':
      return 'bg-sky-600'
    case 'backup':
      return 'bg-indigo-600'
    case 'unused':
      return 'bg-amber-500'
    case 'deprecated':
      return 'bg-orange-500'
    case 'decommissioned':
      return 'bg-rose-600'
  }
}
