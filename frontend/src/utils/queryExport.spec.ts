import { describe, expect, it } from 'vitest'
import { formatResultsCSV, formatResultsJSON, formatResultsMarkdown } from './queryExport'

describe('queryExport utilities', () => {
  const cols = ['id', 'name', 'notes', 'meta']
  const rows: unknown[][] = [
    [1, 'Alpha, "One"', 'line1\nline2', { flag: true }],
    [2, 'Beta | Two', null, 'plain'],
  ]

  it('escapes RFC 4180 CSV fields and exports only selected columns', () => {
    const csv = formatResultsCSV(cols, rows, ['id', 'name', 'meta'])
    expect(csv).toBe(
      'id,name,meta\r\n' +
        '1,"Alpha, ""One""","{""flag"":true}"\r\n' +
        '2,Beta | Two,plain'
    )
    expect(csv).not.toContain('notes')
    expect(formatResultsCSV(cols, rows, [])).toBe('')
  })

  it('formats JSON with only selected columns preserving nulls', () => {
    const raw = formatResultsJSON(cols, rows, ['name', 'notes'])
    expect(JSON.parse(raw)).toEqual([
      { name: 'Alpha, "One"', notes: 'line1\nline2' },
      { name: 'Beta | Two', notes: null },
    ])
  })

  it('escapes pipes and newlines in Markdown tables for selected columns', () => {
    const md = formatResultsMarkdown(cols, rows, ['name', 'notes'])
    expect(md).toBe(
      '| name | notes |\n' +
        '| --- | --- |\n' +
        '| Alpha, "One" | line1 line2 |\n' +
        '| Beta \\| Two |  |'
    )
    expect(formatResultsMarkdown(cols, rows, [])).toBe('')
  })
})
