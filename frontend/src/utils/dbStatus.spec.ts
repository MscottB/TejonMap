import { describe, expect, it } from 'vitest'
import {
  applyDatabaseStatusTag,
  DATABASE_STATUSES,
  extractDatabaseStatus,
  stripDatabaseStatusTags,
} from './dbStatus'
import { applyMarkerTag, extractMarkerType, stripSystemBookmarkTags } from './markers'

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
