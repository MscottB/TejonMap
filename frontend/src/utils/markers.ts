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
    return !clean.startsWith(MARKER_PREFIX) && !clean.startsWith('db_status:')
  })
}

export function applyMarkerTag(tags: string[], next: MarkerType | ''): string[] {
  const base = stripMarkerTags(tags)
  if (!next) return base
  return [`${MARKER_PREFIX}${next}`, ...base]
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
