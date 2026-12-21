import { describe, expect, it } from 'vitest'
import { estimateTokens, splitContextIntoParts } from './contextPrompts'

describe('estimateTokens', () => {
  it('approximates one token per ~4 characters, rounding up', () => {
    expect(estimateTokens(0)).toBe(0)
    expect(estimateTokens(-5)).toBe(0)
    expect(estimateTokens(1)).toBe(1)
    expect(estimateTokens(8)).toBe(2)
    expect(estimateTokens(9)).toBe(3)
  })
})

describe('splitContextIntoParts (F37)', () => {
  it('closes and reopens fenced code blocks across split boundaries', () => {
    const bodyLines = Array.from({ length: 24 }, (_, i) => `SELECT col_${i} FROM dbo.table_${i};`).join('\n')
    const md = `# Schema\n\n\`\`\`sql\n${bodyLines}\n\`\`\`\n\nDone.`
    const parts = splitContextIntoParts(md, 420, 'markdown')
    expect(parts.length).toBeGreaterThanOrEqual(2)

    const first = parts[0]!
    const second = parts[1]!
    // Every intermediate chunk must keep fences balanced (even count of ``` lines).
    for (const part of parts) {
      const fenceLines = part.content.split('\n').filter((line) => /^\s*```/.test(line))
      expect(fenceLines.length % 2).toBe(0)
    }
    expect(first.content).toMatch(/\n```\n\n\[End of Part 1\//)
    expect(second.content).toMatch(/\]\n\n```sql\n/)
  })

  it('never splits surrogate pairs, ZWJ emoji sequences, flags, or combining marks', () => {
    const unit = 'a👨‍👩‍👧‍👦b🇨🇱ce\u0301'
    const longLine = unit.repeat(80)
    const parts = splitContextIntoParts(longLine, 350, 'markdown')
    expect(parts.length).toBeGreaterThan(2)

    const reconstructed: string[] = []
    for (const part of parts) {
      const stripped = part.content
        .replace(/^\[Part \d+\/\d+[^\n]*\]\n\n/, '')
        .replace(/\n\n\[End of Part \d+\/\d+[^\n]*\]$/, '')
      expect(stripped).not.toMatch(/[\uD800-\uDBFF]$/)
      expect(stripped).not.toMatch(/^[\uDC00-\uDFFF]/)
      expect(stripped).not.toMatch(/\u200D$/)
      expect(stripped).not.toMatch(/^\u200D/)
      expect(stripped).not.toMatch(/^\p{M}/u)
      reconstructed.push(stripped)
    }
    expect(reconstructed.join('')).toBe(longLine)
  })
})
