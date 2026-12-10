import { describe, expect, it } from 'vitest'
import {
  applyDatabaseStatusTag,
  DATABASE_STATUSES,
  extractDatabaseStatus,
  stripDatabaseStatusTags,
} from './dbStatus'
import {
  applyAppLabel,
  applyMarkerTag,
  bookmarkSortRank,
  extractAppLabel,
  extractMarkerType,
  stripSystemBookmarkTags,
  UNMARKED_SORT_RANK,
} from './markers'

describe('dbStatus bookmark tag helpers', () => {
  it('extracts valid database statuses and ignores unknown values', () => {
    for (const status of DATABASE_STATUSES) {
      expect(extractDatabaseStatus([`db_status:${status}`, 'custom'])).toBe(status)
    }
    expect(extractDatabaseStatus(['DB_STATUS:DECOMMISSIONED'])).toBe('decommissioned')
    expect(extractDatabaseStatus(['db_status:invalid_value'])).toBe('')
    expect(extractDatabaseStatus(['marker:critical', 'erp'])).toBe('')
  })

  it('applies and clears db_status without clobbering marker or custom tags', () => {
    const initial = ['marker:important', 'finanzas', 'core']
    const withStatus = applyDatabaseStatusTag(initial, 'decommissioned')
    expect(extractDatabaseStatus(withStatus)).toBe('decommissioned')
    expect(extractMarkerType(withStatus)).toBe('important')
    expect(stripSystemBookmarkTags(withStatus)).toEqual(['finanzas', 'core'])

    const updated = applyDatabaseStatusTag(withStatus, 'backup')
    expect(extractDatabaseStatus(updated)).toBe('backup')
    expect(updated.filter((t) => t.startsWith('db_status:'))).toHaveLength(1)

    const afterMarker = applyDatabaseStatusTag(
      applyMarkerTag(stripSystemBookmarkTags(updated), 'critical'),
      extractDatabaseStatus(updated)
    )
    expect(extractMarkerType(afterMarker)).toBe('critical')
    expect(extractDatabaseStatus(afterMarker)).toBe('backup')
    expect(stripSystemBookmarkTags(afterMarker)).toEqual(['finanzas', 'core'])

    const cleared = applyDatabaseStatusTag(updated, '')
    expect(extractDatabaseStatus(cleared)).toBe('')
    expect(stripDatabaseStatusTags(updated)).toEqual(['marker:important', 'finanzas', 'core'])
  })
})

describe('marked-first sort rank and application label tag', () => {
  it('ranks favorites first, then critical, important, review, unmarked, and deprecated last', () => {
    const ranked = [
      { name: 'deprecated favorite', bm: { tags: ['marker:deprecated'], is_favorite: true } },
      { name: 'no bookmark', bm: undefined },
      { name: 'review', bm: { tags: ['marker:review'] } },
      { name: 'label only', bm: { tags: ['app:CRM'] } },
      { name: 'critical', bm: { tags: ['marker:critical'] } },
      { name: 'plain favorite', bm: { tags: [], is_favorite: true } },
      { name: 'important', bm: { tags: ['marker:important'] } },
      { name: 'critical favorite', bm: { tags: ['marker:critical'], is_favorite: true } },
    ]
      .map((item, idx) => ({ ...item, idx }))
      .sort((a, b) => bookmarkSortRank(a.bm) - bookmarkSortRank(b.bm) || a.idx - b.idx)
      .map((item) => item.name)

    expect(ranked).toEqual([
      'critical favorite',
      'plain favorite',
      'critical',
      'important',
      'review',
      'no bookmark',
      'label only',
      'deprecated favorite',
    ])
    expect(bookmarkSortRank({ tags: ['app:CRM', 'db_status:active'] })).toBe(UNMARKED_SORT_RANK)
  })

  it('sets, replaces, truncates and clears the app label without touching other tags', () => {
    const base = ['db_status:active', 'marker:important', 'legacy']
    const labelled = applyAppLabel(base, '  Facturación  ')
    expect(labelled).toEqual([...base, 'app:Facturación'])
    expect(extractAppLabel(labelled)).toBe('Facturación')
    expect(stripSystemBookmarkTags(labelled)).toEqual(['legacy'])

    expect(applyAppLabel(labelled, 'CRM')).toEqual([...base, 'app:CRM'])
    expect(applyAppLabel(labelled, '   ')).toEqual(base)
    expect(extractAppLabel(applyAppLabel([], 'x'.repeat(80)))).toHaveLength(60)
  })
})
