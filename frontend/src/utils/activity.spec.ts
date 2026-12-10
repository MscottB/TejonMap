import { describe, expect, it } from 'vitest'
import { averageInterval } from './activity'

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
