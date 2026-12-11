import { describe, expect, it } from 'vitest'
import { averageInterval, describeFrequency, parseActivityNotes } from './activity'
import type { ActivityStat } from '../types/api'

describe('averageInterval', () => {
  it('picks the unit a person would use', () => {
    expect(averageInterval(0, 3600)).toBeNull()
    expect(averageInterval(5, 0)).toBeNull()
    expect(averageInterval(120, 3600)).toEqual({ n: 30, unit: 'seconds' })
    expect(averageInterval(24, 86400)).toEqual({ n: 1, unit: 'hours' })
    expect(averageInterval(96, 86400)).toEqual({ n: 15, unit: 'minutes' })
    expect(averageInterval(30, 30 * 86400)).toEqual({ n: 1, unit: 'days' })
  })
})

describe('parseActivityNotes', () => {
  it('turns a note into the command that enables what is missing', () => {
    const [denied, unknown] = parseActivityNotes(['pg_cron_denied|Ops DB', 'something_new'], 'tejonmap_ro')
    expect(denied).toMatchObject({ code: 'pg_cron_denied', param: 'Ops DB' })
    expect(denied!.sql).toContain('GRANT USAGE ON SCHEMA cron TO tejonmap_ro;')
    expect(unknown).toEqual({ code: 'something_new', param: '', sql: '' })
    expect(parseActivityNotes(['pg_cron_no_connect|Ops DB'], 'Scan User')[0]!.sql).toBe('GRANT CONNECT ON DATABASE "Ops DB" TO "Scan User";')
    expect(parseActivityNotes(null, 'x')).toEqual([])

    const [psOff, psDenied, noHist] = parseActivityNotes(
      ['mysql_perf_schema_off', 'mysql_perf_schema_denied', 'mysql_events_no_error_history'],
      'tejonmap_ro'
    )
    expect(psOff!.sql).toContain('performance_schema = ON')
    expect(psDenied!.sql).toContain("TO 'tejonmap_ro'@'%';")
    expect(noHist!.sql).toBe('')
  })
})

describe('describeFrequency', () => {
  it('still shows the count when the server does not say since when it counts', () => {
    const t = (key: string, params?: Record<string, string | number>) => `${key}:${params?.runs ?? ''}`
    expect(describeFrequency({ run_count: 7, window_seconds: 0 } as ActivityStat, t)).toBe('activity.runsUnknownSpan:7')
    expect(describeFrequency({ run_count: 0, window_seconds: 0 } as ActivityStat, t)).toBe('activity.neverRan:')
  })
})
