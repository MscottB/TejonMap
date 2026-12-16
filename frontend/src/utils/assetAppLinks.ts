import type { AssetApplicationLink } from '../types/api'

/** Mirrors Go storage.NormalizeApplicationSlug: accent-folded lowercase slug preserving # (sharp) and + (plus). */
export function normalizeApplicationSlug(name: string): string {
  const trimmed = (name ?? '').trim().toLowerCase()
  if (!trimmed) return ''
  const folded = trimmed.normalize('NFD').replace(/[\u0300-\u036f]/g, '')
  let out = ''
  let prevDash = false
  const pushDash = () => {
    if (!prevDash && out.length > 0) {
      out += '-'
      prevDash = true
    }
  }
  for (const ch of folded) {
    if (ch === '#') {
      pushDash()
      out += 'sharp'
      prevDash = false
      continue
    }
    if (ch === '+') {
      pushDash()
      out += 'plus'
      prevDash = false
      continue
    }
    if ((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9')) {
      out += ch
      prevDash = false
    } else {
      pushDash()
    }
  }
  return out.replace(/^-+|-+$/g, '')
}

export function assetLinkLookupKey(kind: string, canonicalKey: string): string {
  return `${kind.trim().toLowerCase()}|${canonicalKey.trim().toLowerCase()}`
}

/** Groups linked applications by lowercase `${asset_kind}|${asset_key}`. */
export function indexAppLinksByAsset(links: AssetApplicationLink[]): Map<string, AssetApplicationLink[]> {
  const map = new Map<string, AssetApplicationLink[]>()
  for (const link of links ?? []) {
    if (!link.asset_kind || !link.asset_key || !link.application_name) continue
    const k = assetLinkLookupKey(link.asset_kind, link.asset_key)
    const bucket = map.get(k)
    if (bucket) {
      if (!bucket.some((x) => x.application_id === link.application_id)) {
        bucket.push(link)
      }
    } else {
      map.set(k, [link])
    }
  }
  return map
}

/** Maps lowercase database_id -> unique linked application names. */
export function indexDbAppNames(links: AssetApplicationLink[]): Map<string, string[]> {
  const map = new Map<string, string[]>()
  for (const link of links ?? []) {
    if (link.asset_kind.toLowerCase() !== 'database' || !link.database_id || !link.application_name) continue
    const dbKey = link.database_id.toLowerCase()
    const bucket = map.get(dbKey)
    if (bucket) {
      if (!bucket.some((n) => n.toLowerCase() === link.application_name.toLowerCase())) {
        bucket.push(link.application_name)
      }
    } else {
      map.set(dbKey, [link.application_name])
    }
  }
  return map
}

/** Deduplicates a local short label against formal linked application names (case-insensitive). */
export function mergeAppAndShortLabels(
  appNames: string[],
  shortLabel: string
): { appNames: string[]; extraShortLabel: string } {
  const cleanApps = Array.from(
    new Map(
      (appNames ?? [])
        .map((n) => n.trim())
        .filter(Boolean)
        .map((n) => [n.toLowerCase(), n] as const)
    ).values()
  )
  const cleanShort = (shortLabel ?? '').trim()
  const dup = cleanShort && cleanApps.some((n) => n.toLowerCase() === cleanShort.toLowerCase())
  return {
    appNames: cleanApps,
    extraShortLabel: dup ? '' : cleanShort,
  }
}

export function appCriticalityPillClass(criticality: string): string {
  switch ((criticality || '').toLowerCase()) {
    case 'critical':
      return 'border-rose-300 bg-rose-50 text-rose-900 hover:bg-rose-100'
    case 'high':
      return 'border-amber-300 bg-amber-50 text-amber-950 hover:bg-amber-100'
    default:
      return 'border-indigo-200 bg-indigo-50 text-indigo-900 hover:bg-indigo-100'
  }
}
