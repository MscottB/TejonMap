import { describe, expect, it } from 'vitest'
import { estimateTokens } from './contextPrompts'

describe('estimateTokens', () => {
  it('approximates one token per ~4 characters, rounding up', () => {
    expect(estimateTokens(0)).toBe(0)
    expect(estimateTokens(-5)).toBe(0)
    expect(estimateTokens(1)).toBe(1)
    expect(estimateTokens(8)).toBe(2)
    expect(estimateTokens(9)).toBe(3)
  })
})
