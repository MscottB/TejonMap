import { t } from '../i18n'
import type { CatalogBookmarkRecord } from '../types/api'
import { extractDatabaseStatus } from './dbStatus'
import { extractAppLabel, extractMarkerType } from './markers'

/** Database bookmarks keyed by lower-cased database id (their `target_id`). */
export type DbBookmarks = Map<string, CatalogBookmarkRecord>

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
export function dbOptionText(name: string, bm?: CatalogBookmarkRecord): string {
  const app = extractAppLabel(bm?.tags)
  const marker = extractMarkerType(bm?.tags)
  const status = extractDatabaseStatus(bm?.tags)
  const hints = [marker && t(`bookmarks.marker_${marker}`), status && t(`logbook.dbStatus_${status}`)].filter(Boolean)
  return `${bm?.is_favorite ? '★ ' : ''}${name}${app ? ` (${app})` : ''}${hints.length ? ` — ${hints.join(' · ')}` : ''}`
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
