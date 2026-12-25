export function stringifyCell(val: unknown): string {
  if (val === null || val === undefined) return ''
  if (typeof val === 'bigint') return val.toString()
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

function trimLeadingWhitespaceOrControl(raw: string): string {
  let i = 0
  while (i < raw.length) {
    const code = raw.charCodeAt(i)
    if (code <= 0x20 || code === 0x7f || /\s/.test(raw[i] ?? '')) {
      i++
      continue
    }
    break
  }
  return raw.slice(i)
}

function sanitizeSpreadsheetFormula(raw: string): string {
  if (!raw) return ''
  if (/^[+-]?\d+(?:[.,]\d+)?$/.test(raw)) return raw
  if (/^[=+\-@\t\r\n]/.test(raw)) return `'${raw}`
  const left = trimLeadingWhitespaceOrControl(raw)
  return /^[=+\-@\t\r\n]/.test(left) ? `'${raw}` : raw
}

function escapeCSVField(raw: string, typedValue?: unknown): string {
  const safe =
    typeof typedValue === 'number' || typeof typedValue === 'bigint'
      ? raw
      : sanitizeSpreadsheetFormula(raw)
  if (safe.includes('"') || safe.includes(',') || safe.includes(';') || safe.includes('\n') || safe.includes('\r')) {
    return `"${safe.replaceAll('"', '""')}"`
  }
  return safe
}

function escapeMarkdownCell(raw: string): string {
  return raw
    .replaceAll('\\', '\\\\')
    .replaceAll('|', '\\|')
    .replaceAll('`', '\\`')
    .replaceAll('<', '\\<')
    .replaceAll('>', '\\>')
    .replaceAll('\r', ' ')
    .replaceAll('\n', ' ')
}

export function formatResultsCSV(
  allColumns: string[],
  rows: unknown[][],
  selectedColumns: string[],
  options?: { includeBom?: boolean }
): string {
  const cols = resolveColumnIndices(allColumns, selectedColumns)
  if (cols.length === 0) return ''
  const lines: string[] = [cols.map((c) => escapeCSVField(c.name)).join(',')]
  for (const row of rows) {
    lines.push(cols.map((c) => escapeCSVField(stringifyCell(row[c.idx]), row[c.idx])).join(','))
  }
  const body = lines.join('\r\n')
  return options?.includeBom ? `\uFEFF${body}` : body
}

function escapeTSVField(raw: string, typedValue?: unknown): string {
  const flat = raw.replaceAll('\r', ' ').replaceAll('\n', ' ').replaceAll('\t', ' ')
  return typeof typedValue === 'number' || typeof typedValue === 'bigint'
    ? flat
    : sanitizeSpreadsheetFormula(flat)
}

export function formatResultsTSV(
  allColumns: string[],
  rows: unknown[][],
  selectedColumns: string[],
  options?: { includeBom?: boolean }
): string {
  const cols = resolveColumnIndices(allColumns, selectedColumns)
  if (cols.length === 0) return ''
  const lines: string[] = [cols.map((c) => escapeTSVField(c.name)).join('\t')]
  for (const row of rows) {
    lines.push(cols.map((c) => escapeTSVField(stringifyCell(row[c.idx]), row[c.idx])).join('\t'))
  }
  const body = lines.join('\r\n')
  return options?.includeBom ? `\uFEFF${body}` : body
}

export function formatRowTSV(
  allColumns: string[],
  row: unknown[],
  selectedColumns: string[]
): string {
  const cols = resolveColumnIndices(allColumns, selectedColumns)
  if (cols.length === 0) return ''
  return cols.map((c) => escapeTSVField(stringifyCell(row[c.idx]), row[c.idx])).join('\t')
}

export function formatRowJSON(
  allColumns: string[],
  row: unknown[],
  selectedColumns: string[]
): string {
  const cols = resolveColumnIndices(allColumns, selectedColumns)
  const obj: Record<string, unknown> = {}
  for (const col of cols) {
    obj[col.name] = row[col.idx] ?? null
  }
  return JSON.stringify(obj, (_, val) => (typeof val === 'bigint' ? val.toString() : val), 2)
}

export function buildSelectTableSQL(
  engine: string | undefined,
  schemaName: string,
  tableName: string
): string {
  const s = schemaName.trim()
  const t = tableName.trim()
  const eng = (engine || '').trim().toLowerCase()
  if (eng === 'postgres') {
    const q = (id: string) => `"${id.replaceAll('"', '""')}"`
    const target = s ? `${q(s)}.${q(t)}` : q(t)
    return `SELECT * FROM ${target} LIMIT 100;`
  }
  if (eng === 'mysql' || eng === 'mariadb') {
    const q = (id: string) => `\`${id.replaceAll('`', '``')}\``
    const target = s ? `${q(s)}.${q(t)}` : q(t)
    return `SELECT * FROM ${target} LIMIT 100;`
  }
  const q = (id: string) => `[${id.replaceAll(']', ']]')}]`
  const target = s ? `${q(s)}.${q(t)}` : q(t)
  return `SELECT TOP 100 * FROM ${target};`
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
  return JSON.stringify(items, (_, val) => (typeof val === 'bigint' ? val.toString() : val), 2)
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
