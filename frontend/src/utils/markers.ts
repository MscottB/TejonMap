export type MarkerType = 'critical' | 'important' | 'review' | 'deprecated'

export const MARKER_TYPES: readonly MarkerType[] = [
  'critical',
  'important',
  'review',
  'deprecated',
]

const MARKER_PREFIX = 'marker:'

export function extractMarkerType(tags?: string[]): MarkerType | '' {
  for (const raw of tags ?? []) {
    const clean = raw.trim().toLowerCase()
    if (!clean.startsWith(MARKER_PREFIX)) continue
    const tier = clean.slice(MARKER_PREFIX.length) as MarkerType
    if (MARKER_TYPES.includes(tier)) return tier
  }
  return ''
}

export function stripMarkerTags(tags?: string[]): string[] {
  return (tags ?? []).filter((raw) => {
    const clean = raw.trim().toLowerCase()
    return !clean.startsWith(MARKER_PREFIX)
  })
}

export function stripSystemBookmarkTags(tags?: string[]): string[] {
  return (tags ?? []).filter((raw) => {
    const clean = raw.trim().toLowerCase()
    return !clean.startsWith(MARKER_PREFIX) && !clean.startsWith('db_status:') && !clean.startsWith(APP_LABEL_PREFIX)
  })
}

// Free-text label shown in parentheses next to a catalog node, e.g. the application that owns it.
export const APP_LABEL_PREFIX = 'app:'

export function extractAppLabel(tags?: string[]): string {
  for (const raw of tags ?? []) {
    const clean = raw.trim()
    if (clean.toLowerCase().startsWith(APP_LABEL_PREFIX)) return clean.slice(APP_LABEL_PREFIX.length).trim()
  }
  return ''
}

export function applyAppLabel(tags: string[], label: string): string[] {
  const base = tags.filter((raw) => !raw.trim().toLowerCase().startsWith(APP_LABEL_PREFIX))
  const clean = label.trim().slice(0, 60)
  return clean ? [...base, `${APP_LABEL_PREFIX}${clean}`] : base
}

export function applyMarkerTag(tags: string[], next: MarkerType | ''): string[] {
  const base = stripMarkerTags(tags)
  if (!next) return base
  return [`${MARKER_PREFIX}${next}`, ...base]
}

export type MarkerFilter = '' | 'any' | 'favorite' | MarkerType
export type MarkerFilterCounts = Record<Exclude<MarkerFilter, ''>, number>

type Markable = { tags?: string[]; is_favorite?: boolean }

export function matchesMarkerFilter(bm: Markable | undefined, filter: MarkerFilter): boolean {
  if (!filter) return true
  if (!bm) return false
  if (filter === 'any') return true
  if (filter === 'favorite') return Boolean(bm.is_favorite)
  return extractMarkerType(bm.tags) === filter
}

export function countMarkerFilters(bookmarks: Iterable<Markable>): MarkerFilterCounts {
  const counts: MarkerFilterCounts = { any: 0, favorite: 0, critical: 0, important: 0, review: 0, deprecated: 0 }
  for (const bm of bookmarks) {
    counts.any++
    if (bm.is_favorite) counts.favorite++
    const tier = extractMarkerType(bm.tags)
    if (tier) counts[tier]++
  }
  return counts
}

export function markerPillClass(tier: MarkerType, active: boolean): string {
  if (!active) {
    return 'border-slate-300 bg-white text-slate-700 hover:bg-slate-100'
  }
  switch (tier) {
    case 'critical':
      return 'border-rose-400 bg-rose-100 text-rose-900'
    case 'important':
      return 'border-amber-400 bg-amber-100 text-amber-950'
    case 'review':
      return 'border-sky-400 bg-sky-100 text-sky-900'
    case 'deprecated':
      return 'border-slate-400 bg-slate-200 text-slate-800'
  }
}

export function markerDotClass(tier: MarkerType): string {
  switch (tier) {
    case 'critical':
      return 'bg-rose-600'
    case 'important':
      return 'bg-amber-500'
    case 'review':
      return 'bg-sky-600'
    case 'deprecated':
      return 'bg-slate-500'
  }
}

export function markerBadgeClass(tier: MarkerType): string {
  switch (tier) {
    case 'critical':
      return 'border-rose-300 bg-rose-50 text-rose-900'
    case 'important':
      return 'border-amber-300 bg-amber-50 text-amber-950'
    case 'review':
      return 'border-sky-300 bg-sky-50 text-sky-900'
    case 'deprecated':
      return 'border-slate-300 bg-slate-100 text-slate-700'
  }
}

/** Rank of a node without bookmark, favorite or marker in the "marked first" order. */
export const UNMARKED_SORT_RANK = 7

/**
 * Sort rank for "marked first" lists, lower first: favorites (critical, important, review, plain),
 * then non-favorites (critical, important, review), then unmarked, and deprecated always last.
 */
export function bookmarkSortRank(bm: Markable | undefined): number {
  if (!bm) return UNMARKED_SORT_RANK
  const tier = extractMarkerType(bm.tags)
  if (tier === 'deprecated') return UNMARKED_SORT_RANK + 1
  const tierRank = tier === 'critical' ? 0 : tier === 'important' ? 1 : tier === 'review' ? 2 : 3
  return (bm.is_favorite ? 0 : 4) + tierRank
}
