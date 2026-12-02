function stringifyCell(val: unknown): string {
  if (val === null || val === undefined) return ''
  if (typeof val === 'object') {
    try {
      return JSON.stringify(val)
    } catch {
      return String(val)
    }
  }
  return String(val)
}

function resolveColumnIndices(allColumns: string[], selectedColumns: string[]): Array<{ idx: number; name: string }> {
  const wanted = new Set(selectedColumns)
  return allColumns
    .map((name, idx) => ({ idx, name }))
    .filter((item) => wanted.has(item.name))
}

function escapeCSVField(raw: string): string {
  if (raw.includes('"') || raw.includes(',') || raw.includes('\n') || raw.includes('\r')) {
    return `"${raw.replaceAll('"', '""')}"`
  }
  return raw
}

function escapeMarkdownCell(raw: string): string {
  return raw.replaceAll('|', '\\|').replaceAll('\r', ' ').replaceAll('\n', ' ')
}

export function formatResultsCSV(
  allColumns: string[],
  rows: unknown[][],
  selectedColumns: string[]
): string {
  const cols = resolveColumnIndices(allColumns, selectedColumns)
  if (cols.length === 0) return ''
  const lines: string[] = [cols.map((c) => escapeCSVField(c.name)).join(',')]
  for (const row of rows) {
    lines.push(cols.map((c) => escapeCSVField(stringifyCell(row[c.idx]))).join(','))
  }
  return lines.join('\r\n')
}

export function formatResultsJSON(
  allColumns: string[],
  rows: unknown[][],
  selectedColumns: string[]
): string {
  const cols = resolveColumnIndices(allColumns, selectedColumns)
  const items = rows.map((row) => {
    const obj: Record<string, unknown> = {}
    for (const col of cols) {
      obj[col.name] = row[col.idx] ?? null
    }
    return obj
  })
  return JSON.stringify(items, null, 2)
}

export function formatResultsMarkdown(
  allColumns: string[],
  rows: unknown[][],
  selectedColumns: string[]
): string {
  const cols = resolveColumnIndices(allColumns, selectedColumns)
  if (cols.length === 0) return ''
  const header = `| ${cols.map((c) => escapeMarkdownCell(c.name)).join(' | ')} |`
  const sep = `| ${cols.map(() => '---').join(' | ')} |`
  const body = rows.map(
    (row) => `| ${cols.map((c) => escapeMarkdownCell(stringifyCell(row[c.idx]))).join(' | ')} |`
  )
  return [header, sep, ...body].join('\n')
}
