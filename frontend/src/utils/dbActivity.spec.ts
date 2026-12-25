import { describe, expect, it } from 'vitest'
import { setLocale, t } from '../i18n'
import type { DatabaseActivitySummary } from '../types/api'
import {
  activityBadgeClass,
  compareActivityIdleFirst,
  formatActivityShortLabel,
  formatActivityTooltip,
} from './dbActivity'

const base: DatabaseActivitySummary = {
  verdict: 'unknown',
  days_since_activity: -1,
  observation_days: -1,
  read_ops: 0,
  write_ops: 0,
  active_sessions: 0,
  inbound_refs: 0,
}

describe('dbActivity utils', () => {
  it('formats labels, classes, and honest tooltips for all verdicts in ES and EN', () => {
    setLocale('es')

    const quiet90: DatabaseActivitySummary = {
      ...base,
      verdict: 'quiet',
      days_since_activity: 120,
      last_activity_at: '2026-08-24 10:00:00',
      observation_since: '2026-12-20 00:00:00',
      activity_source: 'native',
      restarted_after_last_use: true,
      inbound_refs: 3,
    }
    expect(activityBadgeClass(quiet90)).toContain('rose')
    expect(formatActivityShortLabel(quiet90, t)).toContain('120')
    const tip = formatActivityTooltip(quiet90, t, 'es')
    expect(tip).toContain('3')
    expect(tip).toContain('reinic')

    const deltaActive: DatabaseActivitySummary = {
      ...base,
      verdict: 'active',
      days_since_activity: 2,
      last_activity_at: '2026-12-20T10:00:00Z',
      activity_source: 'delta',
    }
    expect(activityBadgeClass(deltaActive)).toContain('emerald')
    expect(formatActivityTooltip(deltaActive, t, 'es')).toContain('delta')

    const sessActive: DatabaseActivitySummary = {
      ...base,
      verdict: 'active',
      active_sessions: 4,
      days_since_activity: 0,
      captured_at: '2026-12-18T15:00:00Z',
    }
    expect(formatActivityShortLabel(sessActive, t, 'es')).toContain('4')
    expect(formatActivityShortLabel(sessActive, t, 'es')).toContain('2026')
    expect(formatActivityTooltip(sessActive, t, 'es')).toContain('Escaneado:')

    const shortWin: DatabaseActivitySummary = {
      ...base,
      verdict: 'short_window',
      observation_days: 3,
    }
    expect(formatActivityShortLabel(shortWin, t)).toContain('3')
    expect(formatActivityShortLabel({ ...base, verdict: 'active_no_date' }, t)).not.toBe('')
    expect(formatActivityShortLabel(base, t)).toBe('')

    setLocale('en')
    expect(formatActivityShortLabel(quiet90, t)).toContain('Idle')
    expect(formatActivityTooltip(quiet90, t, 'en')).toContain('restarted')
  })

  it('sorts quietest databases first, then short_window, unknown, active_no_date, and oldest active first', () => {
    const rows: Array<{ name: string; act?: DatabaseActivitySummary }> = [
      { name: 'ActiveToday', act: { ...base, verdict: 'active', days_since_activity: 0 } },
      { name: 'Active10d', act: { ...base, verdict: 'active', days_since_activity: 10 } },
      { name: 'CountersOnly', act: { ...base, verdict: 'active_no_date' } },
      { name: 'NoData' },
      { name: 'ShortWin', act: { ...base, verdict: 'short_window', observation_days: 2 } },
      { name: 'Quiet40d', act: { ...base, verdict: 'quiet', days_since_activity: 40 } },
      { name: 'Quiet180d', act: { ...base, verdict: 'quiet', days_since_activity: 180 } },
    ]
    rows.sort((a, b) => compareActivityIdleFirst(a.act, b.act, a.name, b.name))
    expect(rows.map((r) => r.name)).toEqual([
      'Quiet180d',
      'Quiet40d',
      'ShortWin',
      'NoData',
      'CountersOnly',
      'Active10d',
      'ActiveToday',
    ])
  })
})
