import { describe, expect, it } from 'vitest'
import { formatLocalDate, formatLocalDateTime } from './dateFormat'

describe('dateFormat (G18)', () => {
  it('keeps date-only YYYY-MM-DD on the same calendar day regardless of negative UTC offset', () => {
    const es = formatLocalDate('2026-12-22', 'es')
    expect(es).toBe('22/12/2026')
    const en = formatLocalDate('2026-12-22', 'en')
    expect(en).toBe('12/22/2026')
  })

  it('renders equivalent UTC Z and -03:00 RFC3339 timestamps identically', () => {
    const utc = formatLocalDateTime('2026-12-22T15:00:00Z', 'es')
    const santiago = formatLocalDateTime('2026-12-22T12:00:00-03:00', 'es')
    expect(santiago).toBe(utc)
  })
})
