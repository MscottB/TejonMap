import { describe, expect, it } from 'vitest'
import {
  buildSelectTableSQL,
  formatResultsCSV,
  formatResultsJSON,
  formatResultsMarkdown,
  formatResultsTSV,
  formatRowJSON,
  formatRowTSV,
  stringifyCell,
} from './queryExport'

describe('queryExport utilities', () => {
  const cols = ['id', 'name', 'notes', 'meta']
  const rows: unknown[][] = [
    [1, 'Alpha, "One"', 'line1\nline2', { flag: true }],
    [2, 'Beta | Two', null, 'plain'],
  ]

  it('escapes RFC 4180 CSV fields, omits BOM by default for clipboard, includes BOM when includeBom=true, and exports only selected columns', () => {
    const csv = formatResultsCSV(cols, rows, ['id', 'name', 'meta'])
    expect(csv).toBe(
      'id,name,meta\r\n' +
        '1,"Alpha, ""One""","{""flag"":true}"\r\n' +
        '2,Beta | Two,plain'
    )
    expect(csv.startsWith('\uFEFF')).toBe(false)
    expect(formatResultsCSV(cols, rows, ['id', 'name'], { includeBom: true }).startsWith('\uFEFF')).toBe(true)
    expect(csv).not.toContain('notes')
    expect(formatResultsCSV(cols, rows, [])).toBe('')
  })

  it('formats JSON with only selected columns preserving nulls and stringifying bigints', () => {
    const raw = formatResultsJSON(['name', 'notes', 'big'], [['Alpha', null, 9007199254740993123n]], ['name', 'notes', 'big'])
    expect(JSON.parse(raw)).toEqual([
      { name: 'Alpha', notes: null, big: '9007199254740993123' },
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

  it('neutralizes formula prefixes in headers/cells while preserving numeric and pure signed decimals, escapes Markdown symbols, and stringifies bigints/nulls', () => {
    expect(stringifyCell(null)).toBe('')
    expect(stringifyCell(9007199254740993123n)).toBe('9007199254740993123')

    const secCols = ['=formula', 'md']
    const secRows: unknown[][] = [
      ['=CMD()', 'a\\b|c`d<script>'],
      ['+1+1', -5],
      ['-2+3', '-5'],
      ['@SUM(A1)', '+3.14'],
      ['\tcmd', '  =1+1'],
      ['+34 600 123', 42],
    ]

    const csv = formatResultsCSV(secCols, secRows, secCols, { includeBom: true })
    expect(csv.startsWith('\uFEFF')).toBe(true)
    expect(csv).toContain("'=formula")
    expect(csv).toContain("'=CMD()")
    expect(csv).toContain("'+1+1")
    expect(csv).toContain("'-2+3")
    expect(csv).toContain("'@SUM(A1)")
    expect(csv).toContain("'\tcmd")
    expect(csv).toContain("'  =1+1")
    expect(csv).toContain("'+34 600 123")
    expect(csv).not.toContain("'-5")
    expect(csv).not.toContain("'+3.14")

    const md = formatResultsMarkdown(secCols, secRows, secCols)
    expect(md).toContain('a\\\\b\\|c\\`d\\<script\\>')
  })

  it('formats TSV with formula sanitization and builds dialect-specific SELECT templates & row exports', () => {
    const tsv = formatResultsTSV(
      ['id', '=note'],
      [
        [1, 'hello\tworld\nline2'],
        [2, '=SUM(A1)'],
      ],
      ['id', '=note'],
      { includeBom: true }
    )
    expect(tsv.startsWith('\uFEFF')).toBe(true)
    expect(tsv).toBe("\uFEFFid\t'=note\r\n1\thello world line2\r\n2\t'=SUM(A1)")

    expect(formatRowTSV(['a', 'b', 'c'], [10, 'x\ty', null], ['a', 'b'])).toBe('10\tx y')
    expect(JSON.parse(formatRowJSON(['a', 'b', 'c'], [10, 'ok', null], ['a', 'c']))).toEqual({
      a: 10,
      c: null,
    })

    expect(buildSelectTableSQL('mssql', 'dbo', 'Orders')).toBe('SELECT TOP 100 * FROM [dbo].[Orders];')
    expect(buildSelectTableSQL('postgres', 'public', 'orders')).toBe('SELECT * FROM "public"."orders" LIMIT 100;')
    expect(buildSelectTableSQL('mysql', '', 'orders')).toBe('SELECT * FROM `orders` LIMIT 100;')
    expect(buildSelectTableSQL('mariadb', 'sales', 'order`items')).toBe('SELECT * FROM `sales`.`order``items` LIMIT 100;')
  })
})
