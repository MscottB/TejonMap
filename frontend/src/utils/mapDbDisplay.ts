import type { MessageKey } from '../i18n/locales/es'
import type { AssetApplicationLink, CatalogBookmarkRecord } from '../types/api'
import { annotationKeyDatabase } from './annotations'
import { assetLinkLookupKey, indexAppLinksByAsset, mergeAppAndShortLabels } from './assetAppLinks'
import {
  dbStatusBadgeClass,
  dbStatusBilingualTerms,
  extractDatabaseStatus,
  type DatabaseStatus,
} from './dbStatus'
import {
  bookmarkSortRank,
  extractAppLabel,
  extractMarkerType,
  markerDotClass,
  UNMARKED_SORT_RANK,
  type MarkerType,
} from './markers'
import { formatSizeMB } from './storageSizing'

type TranslateFn = (key: MessageKey, params?: Record<string, string | number>) => string

export interface EnrichedMapDatabase {
  id: string
  name: string
  state: string
  sizeMB: number
  sizeLabel: string
  appSuffix: string
  status: DatabaseStatus | ''
  statusLabel: string
  statusBadgeClass: string
  marker: MarkerType | ''
  markerDotClass: string
  markerLabel: string
  notePreview: string
  hasNote: boolean
  sortRank: number
  searchText: string
  tooltip: string
}

export function enrichAndSortMapDatabases(
  serverId: string,
  dbs: Array<{ id: string; name: string; state?: string; size_mb?: number }>,
  bookmarks: CatalogBookmarkRecord[],
  assetAppLinks: AssetApplicationLink[],
  databaseNotes: Record<string, string>,
  t: TranslateFn
): EnrichedMapDatabase[] {
  const dbBookmarkById = new Map<string, CatalogBookmarkRecord>()
  for (const bm of bookmarks ?? []) {
    if (bm.target_kind.toLowerCase() !== 'database') continue
    dbBookmarkById.set(bm.target_id.toLowerCase(), bm)
  }

  const appLinksByAsset = indexAppLinksByAsset(assetAppLinks ?? [])
  const notesLower = new Map<string, string>()
  for (const [k, v] of Object.entries(databaseNotes ?? {})) {
    if (v && v.trim()) notesLower.set(k.toLowerCase(), v.trim())
  }

  const enriched: EnrichedMapDatabase[] = dbs.map((db) => {
    const bm = dbBookmarkById.get(db.id.toLowerCase())
    const status = extractDatabaseStatus(bm?.tags)
    const statusLabel = status ? t(`logbook.dbStatus_${status}` as MessageKey) : ''
    const statusClass = status ? dbStatusBadgeClass(status) : ''
    const marker = extractMarkerType(bm?.tags)
    const markerClass = marker ? markerDotClass(marker) : ''
    const markerLbl = marker ? t(`bookmarks.marker_${marker}` as MessageKey) : ''
    const sortRank = bm ? bookmarkSortRank(bm) : UNMARKED_SORT_RANK

    const canonicalKey = serverId ? annotationKeyDatabase(serverId, db.name) : ''
    const linkedApps = canonicalKey
      ? (appLinksByAsset.get(assetLinkLookupKey('database', canonicalKey)) ?? []).map((l) => l.application_name)
      : []
    const shortLabel = extractAppLabel(bm?.tags)
    const { appNames, extraShortLabel } = mergeAppAndShortLabels(linkedApps, shortLabel)
    const appSuffix = [...appNames, ...(extraShortLabel ? [extraShortLabel] : [])].join(', ')

    const notePreview = canonicalKey ? (notesLower.get(canonicalKey.toLowerCase()) ?? '') : ''
    const hasNote = notePreview.length > 0

    const sizeMB = typeof db.size_mb === 'number' && Number.isFinite(db.size_mb) && db.size_mb > 0 ? db.size_mb : 0
    const sizeLabel = formatSizeMB(sizeMB)
    const tooltipParts = [db.name]
    if (appSuffix) tooltipParts.push(`(${appSuffix})`)
    if (sizeLabel) tooltipParts.push(`[${sizeLabel}]`)
    if (statusLabel) tooltipParts.push(`[${statusLabel}]`)
    if (markerLbl) tooltipParts.push(`· ${markerLbl}`)
    if (notePreview) tooltipParts.push(`— ${notePreview}`)

    const searchParts = [
      db.name,
      appSuffix,
      statusLabel,
      status ? dbStatusBilingualTerms(status) : '',
      markerLbl,
      notePreview,
    ].filter(Boolean)

    return {
      id: db.id,
      name: db.name,
      state: db.state ?? '',
      sizeMB,
      sizeLabel,
      appSuffix,
      status,
      statusLabel,
      statusBadgeClass: statusClass,
      marker,
      markerDotClass: markerClass,
      markerLabel: markerLbl,
      notePreview,
      hasNote,
      sortRank,
      searchText: searchParts.join(' '),
      tooltip: tooltipParts.join(' '),
    }
  })

  return enriched.sort((a, b) => a.sortRank - b.sortRank || a.name.localeCompare(b.name))
}
