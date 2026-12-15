import { t } from '../i18n'
import type { CatalogBookmarkRecord } from '../types/api'
import { indexDbAppNames, mergeAppAndShortLabels } from './assetAppLinks'
import { extractDatabaseStatus } from './dbStatus'
import { extractAppLabel, extractMarkerType } from './markers'

/** Database bookmarks keyed by lower-cased database id (their `target_id`). */
export type DbBookmarks = Map<string, CatalogBookmarkRecord>
/** Database formal application names keyed by lower-cased database id. */
export type DbAppNames = Map<string, string[]>

export { indexDbAppNames }

export function indexDbBookmarks(list: CatalogBookmarkRecord[]): DbBookmarks {
  const map: DbBookmarks = new Map()
  for (const bm of list) {
    if (bm.target_kind.toLowerCase() === 'database') map.set(bm.target_id.toLowerCase(), bm)
  }
  return map
}

export function isMarkedDb(bm?: CatalogBookmarkRecord): boolean {
  return Boolean(bm && (bm.is_favorite || extractMarkerType(bm.tags) || extractDatabaseStatus(bm.tags)))
}

// A native <option> cannot hold coloured dots, so the marks travel as text:
// "★ CoreERP (Facturación) — Crítico · Activa".
export function dbOptionText(name: string, bm?: CatalogBookmarkRecord, appNames?: string[]): string {
  const { appNames: formalApps, extraShortLabel } = mergeAppAndShortLabels(appNames ?? [], extractAppLabel(bm?.tags))
  const parenParts = [...formalApps, ...(extraShortLabel ? [extraShortLabel] : [])]
  const appText = parenParts.join(', ')
  const marker = extractMarkerType(bm?.tags)
  const status = extractDatabaseStatus(bm?.tags)
  const hints = [marker && t(`bookmarks.marker_${marker}`), status && t(`logbook.dbStatus_${status}`)].filter(Boolean)
  return `${bm?.is_favorite ? '★ ' : ''}${name}${appText ? ` (${appText})` : ''}${hints.length ? ` — ${hints.join(' · ')}` : ''}`
}

/** Marked databases first, as <optgroup>s. Empty when nothing is marked: render the plain list then. */
export function groupMarkedFirst<T>(
  items: T[],
  bookmarkOf: (item: T) => CatalogBookmarkRecord | undefined
): Array<{ label: string; items: T[] }> {
  const marked = items.filter((item) => isMarkedDb(bookmarkOf(item)))
  if (marked.length === 0) return []
  const others = items.filter((item) => !isMarkedDb(bookmarkOf(item)))
  return [
    { label: t('queries.dbGroupMarked'), items: marked },
    { label: t('queries.dbGroupOthers'), items: others },
  ].filter((group) => group.items.length > 0)
}
