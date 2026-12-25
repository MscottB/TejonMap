import type {
  CatalogBookmarkRecord,
  ColumnRecord,
  DatabaseStorageInfo,
  DBObjectRecord,
  ObjectStorageInfo,
} from '../types/models'

export type ColumnWeightCategory = 'binary' | 'large_text' | 'json_xml' | 'spatial_complex'

export interface ColumnSizeHint {
  category: ColumnWeightCategory | null
  isHeavy: boolean
  fixedBytes: number | null
  pgAvgWidth: number | null
  estimatedColumnMB: number | null
}

export function roundMB(value: number | null | undefined): number {
  if (value == null || !Number.isFinite(value) || value <= 0) return 0
  return Math.round(value * 10000) / 10000
}

export function formatSizeMB(mb: number | null | undefined): string {
  if (mb == null || !Number.isFinite(mb) || mb <= 0) return ''
  if (mb < 0.1) {
    const kb = mb * 1024
    if (kb < 1) return '< 1 KB'
    return `${Math.round(kb)} KB`
  }
  if (mb < 10) return `${mb.toFixed(2)} MB`
  if (mb < 1024) return `${mb.toFixed(1)} MB`
  const gb = mb / 1024
  if (gb < 1024) return `${gb.toFixed(2)} GB`
  return `${(gb / 1024).toFixed(2)} TB`
}

export function isDatabaseSizeMeasured(sizeMB: number | null | undefined, metadataJSON?: string | null): boolean {
  if (sizeMB != null && Number.isFinite(sizeMB) && sizeMB > 0) return true
  const raw = (metadataJSON ?? '').trim()
  if (!raw) return false
  try {
    const parsed = JSON.parse(raw) as { size_measured?: boolean; storage?: { measured_at?: string } }
    if (typeof parsed.size_measured === 'boolean') return parsed.size_measured
    return Boolean(parsed.storage?.measured_at)
  } catch {
    return false
  }
}

export function parseDatabaseStorage(metadataJSON?: string | null): DatabaseStorageInfo | null {
  const raw = (metadataJSON ?? '').trim()
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw) as { storage?: DatabaseStorageInfo }
    const s = parsed?.storage
    if (!s || typeof s !== 'object') return null
    const info: DatabaseStorageInfo = {
      data_mb: roundMB(s.data_mb),
      index_mb: roundMB(s.index_mb),
      log_mb: roundMB(s.log_mb),
      data_free_mb: roundMB(s.data_free_mb),
      measured_at: typeof s.measured_at === 'string' ? s.measured_at : undefined,
    }
    if (
      (info.data_mb ?? 0) <= 0 &&
      (info.index_mb ?? 0) <= 0 &&
      (info.log_mb ?? 0) <= 0 &&
      (info.data_free_mb ?? 0) <= 0
    ) {
      return null
    }
    return info
  } catch {
    return null
  }
}

export function parseObjectStorage(metadataJSON?: string | null): ObjectStorageInfo | null {
  const raw = (metadataJSON ?? '').trim()
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw) as { storage?: ObjectStorageInfo }
    const s = parsed?.storage
    if (!s || typeof s !== 'object') return null
    const widths: Record<string, number> = {}
    if (s.col_avg_width && typeof s.col_avg_width === 'object') {
      for (const [col, w] of Object.entries(s.col_avg_width)) {
        if (typeof w === 'number' && Number.isFinite(w) && w > 0) {
          widths[col] = Math.round(w)
        }
      }
    }
    const info: ObjectStorageInfo = {
      total_mb: roundMB(s.total_mb),
      data_mb: roundMB(s.data_mb),
      index_mb: roundMB(s.index_mb),
      lob_mb: roundMB(s.lob_mb),
      data_free_mb: roundMB(s.data_free_mb),
      ...(Object.keys(widths).length > 0 ? { col_avg_width: widths } : {}),
    }
    if (
      (info.total_mb ?? 0) <= 0 &&
      (info.data_mb ?? 0) <= 0 &&
      (info.index_mb ?? 0) <= 0 &&
      (info.lob_mb ?? 0) <= 0 &&
      (info.data_free_mb ?? 0) <= 0 &&
      !info.col_avg_width
    ) {
      return null
    }
    return info
  } catch {
    return null
  }
}

export function objectTotalSizeMB(obj: Pick<DBObjectRecord, 'metadata_json'>): number {
  const info = parseObjectStorage(obj.metadata_json)
  if (!info) return 0
  if ((info.total_mb ?? 0) > 0) return info.total_mb ?? 0
  return roundMB((info.data_mb ?? 0) + (info.index_mb ?? 0) + (info.lob_mb ?? 0))
}

export function columnWeightLabelKey(
  cat: ColumnWeightCategory
): 'storage.binaryBadge' | 'storage.lobBadge' | 'storage.jsonXmlBadge' | 'storage.complexBadge' {
  switch (cat) {
    case 'binary':
      return 'storage.binaryBadge'
    case 'large_text':
      return 'storage.lobBadge'
    case 'json_xml':
      return 'storage.jsonXmlBadge'
    case 'spatial_complex':
      return 'storage.complexBadge'
  }
}

export function columnWeightBadgeClass(cat: ColumnWeightCategory): string {
  if (cat === 'binary') return 'bg-amber-100 text-amber-900 border-amber-300'
  if (cat === 'large_text') return 'bg-orange-50 text-orange-900 border-orange-200'
  if (cat === 'json_xml') return 'bg-indigo-50 text-indigo-800 border-indigo-200'
  return 'bg-slate-100 text-slate-700 border-slate-300'
}

// Sums bookmarked storage with server > database > object precedence so nested assets never double-count.
export function sumDeduplicatedBookmarkSizeMB(
  items: Pick<CatalogBookmarkRecord, 'target_kind' | 'target_id' | 'server_id' | 'database_id' | 'size_mb'>[]
): number {
  const countedServers = new Set<string>()
  const countedDBs = new Set<string>()
  let total = 0

  for (const item of items) {
    if (item.target_kind.toLowerCase() === 'server' && (item.size_mb ?? 0) > 0) {
      const id = item.target_id.toLowerCase()
      if (!countedServers.has(id)) {
        countedServers.add(id)
        total += item.size_mb ?? 0
      }
    }
  }
  for (const item of items) {
    if (item.target_kind.toLowerCase() === 'database' && (item.size_mb ?? 0) > 0) {
      if (countedServers.has((item.server_id || '').toLowerCase())) continue
      const id = item.target_id.toLowerCase()
      if (!countedDBs.has(id)) {
        countedDBs.add(id)
        total += item.size_mb ?? 0
      }
    }
  }
  for (const item of items) {
    if (item.target_kind.toLowerCase() === 'object' && (item.size_mb ?? 0) > 0) {
      if (countedServers.has((item.server_id || '').toLowerCase())) continue
      if (countedDBs.has((item.database_id || '').toLowerCase())) continue
      total += item.size_mb ?? 0
    }
  }
  return roundMB(total)
}

function classifyHeavyType(lowerType: string): ColumnWeightCategory | null {
  if (!lowerType) return null
  if (
    /\b(image|bytea|longblob|mediumblob|tinyblob|blob|bfile|long\s+raw|raw)\b/.test(lowerType) ||
    /\bvarbinary\s*\(\s*(?:max|-1)\s*\)/.test(lowerType) ||
    /\bvarbinary\s*\(\s*([4-9]\d{3}|\d{5,})\s*\)/.test(lowerType)
  ) {
    return 'binary'
  }
  if (
    /\b(xml|jsonb|json)\b/.test(lowerType)
  ) {
    return 'json_xml'
  }
  if (
    /\b(geography|geometry|hierarchyid|sql_variant)\b/.test(lowerType) ||
    /\[\s*\]/.test(lowerType)
  ) {
    return 'spatial_complex'
  }
  if (
    /\b(ntext|text|longtext|mediumtext|clob|nclob)\b/.test(lowerType) ||
    /\bn?varchar2?\s*\(\s*(?:max|-1)\s*\)/.test(lowerType) ||
    /^character varying(?:\s*\(\s*max\s*\))?$/.test(lowerType)
  ) {
    return 'large_text'
  }
  const charVaryingMatch = lowerType.match(/^character varying\s*\(\s*(\d+)\s*\)$/)
  if (charVaryingMatch?.[1]) {
    const len = Number.parseInt(charVaryingMatch[1], 10)
    if (Number.isFinite(len) && len >= 4000) return 'large_text'
  }
  const varcharMatch = lowerType.match(/\b(n?varchar2?)\s*\(\s*(\d+)\s*\)/)
  if (varcharMatch?.[1] && varcharMatch?.[2]) {
    const len = Number.parseInt(varcharMatch[2], 10)
    const threshold = varcharMatch[1] === 'nvarchar' ? 2000 : 4000
    if (Number.isFinite(len) && len >= threshold) return 'large_text'
  }
  return null
}

function computeFixedBytes(lowerType: string): number | null {
  if (/^(?:timestamp|time)(?:\s*\(\s*\d+\s*\))?(?:\s+(?:with|without)\s+time\s+zone)?$/.test(lowerType)) {
    return 8
  }
  const baseMatch = lowerType.match(/^([a-z0-9_ ]+?)(?:\s*\(\s*([^)]*)\s*\))?(?:\s+unsigned)?$/)
  if (!baseMatch?.[1]) return null
  const base = baseMatch[1].replace(/\s+/g, ' ').trim()
  const arg = (baseMatch[2] ?? '').trim()

  switch (base) {
    case 'bit':
    case 'bool':
    case 'boolean':
    case 'tinyint':
      return 1
    case 'smallint':
    case 'int2':
      return 2
    case 'mediumint':
      return 3
    case 'int':
    case 'integer':
    case 'int4':
    case 'real':
    case 'float4':
    case 'date':
    case 'smalldatetime':
    case 'smallmoney':
      return 4
    case 'float': {
      if (arg) {
        const p = Number.parseInt(arg, 10)
        if (Number.isFinite(p) && p >= 1 && p <= 24) return 4
      }
      return 8
    }
    case 'bigint':
    case 'int8':
    case 'float8':
    case 'double':
    case 'double precision':
    case 'datetime':
    case 'timestamp':
    case 'timestamptz':
    case 'timestamp without time zone':
    case 'timestamp with time zone':
    case 'money':
    case 'time':
    case 'timetz':
    case 'time without time zone':
    case 'time with time zone':
      return 8
    case 'datetime2': {
      if (arg) {
        const p = Number.parseInt(arg, 10)
        if (Number.isFinite(p) && p >= 0) {
          if (p <= 2) return 6
          if (p <= 4) return 7
          return 8
        }
      }
      return 8
    }
    case 'datetimeoffset': {
      if (arg) {
        const p = Number.parseInt(arg, 10)
        if (Number.isFinite(p) && p >= 0) {
          if (p <= 2) return 8
          if (p <= 4) return 9
          return 10
        }
      }
      return 10
    }
    case 'uniqueidentifier':
    case 'uuid':
      return 16
    case 'decimal':
    case 'numeric': {
      const pRaw = arg.split(',')[0]?.trim() ?? ''
      const precision = Number.parseInt(pRaw, 10)
      if (!Number.isFinite(precision) || precision <= 0) return 9
      if (precision <= 9) return 5
      if (precision <= 19) return 9
      if (precision <= 28) return 13
      return 17
    }
    case 'char':
    case 'character':
    case 'bpchar':
    case 'binary': {
      const n = Number.parseInt(arg, 10)
      return Number.isFinite(n) && n > 0 ? n : null
    }
    case 'nchar': {
      const n = Number.parseInt(arg, 10)
      return Number.isFinite(n) && n > 0 ? n * 2 : null
    }
    default:
      return null
  }
}

export function analyzeColumnSizing(
  col: Pick<ColumnRecord, 'name' | 'data_type'>,
  opts?: { rowEstimate?: number; pgAvgWidth?: number }
): ColumnSizeHint {
  const lowerType = (col.data_type ?? '').trim().toLowerCase()
  const category = classifyHeavyType(lowerType)
  const fixedBytes = category ? null : computeFixedBytes(lowerType)
  const pgAvgWidth =
    opts?.pgAvgWidth != null && Number.isFinite(opts.pgAvgWidth) && opts.pgAvgWidth > 0
      ? Math.round(opts.pgAvgWidth)
      : null
  const rowEst = opts?.rowEstimate ?? 0
  const estimatedColumnMB =
    pgAvgWidth != null && rowEst > 0 ? (pgAvgWidth * rowEst) / 1048576 : null

  return {
    category,
    isHeavy: category !== null,
    fixedBytes,
    pgAvgWidth,
    estimatedColumnMB,
  }
}

function escapeCsvCell(raw: string): string {
  const val = String(raw ?? '')
  const safe = /^[=+\-@\t\r]/.test(val) ? `'${val}` : val
  if (/[",;\r\n]/.test(safe)) {
    return `"${safe.replace(/"/g, '""')}"`
  }
  return safe
}

function escapeMdCell(raw: string): string {
  return String(raw ?? '')
    .replace(/\|/g, '\\|')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/\r?\n/g, ' ')
    .trim()
}

function sanitizeSecretsText(raw: string): string {
  if (!raw) return ''
  return raw
    .replace(/(\bAuthorization\s*:\s*(?:Bearer|Basic|Token|ApiKey)\s+)([^\s'";,\r\n}]+)/gi, '$1***REDACTED***')
    .replace(
      /(^|[^A-Za-z0-9_])((?:[A-Za-z0-9_]*_)?(?:password|passwd|passphrase|pass|pwd|secret_?key|secret|token|api_?key|access_?key|account_?key|private_?key|sig)\s*=\s*)(?:'(?:''|[^'])*'|"[^"]*"|[^\s;'",)]+)/gi,
      '$1$2***REDACTED***'
    )
}

function redactHostAndIPs(raw: string, serverName: string): string {
  let out = sanitizeSecretsText(raw)
  const ipMap = new Map<string, string>()
  let ipSeq = 0
  out = out.replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g, (ip) => {
    const key = ip.toLowerCase()
    const existing = ipMap.get(key)
    if (existing) return existing
    const alias = `IP_${String(++ipSeq).padStart(2, '0')}`
    ipMap.set(key, alias)
    return alias
  })
  const trimmedSrv = serverName.trim()
  if (trimmedSrv) {
    const escaped = trimmedSrv.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    out = out.replace(new RegExp(escaped, 'gi'), 'HOST_01')
  }
  return out
}

export interface DatabaseSizingExportInput {
  serverName: string
  databaseName: string
  databaseSizeMB: number
  databaseStorage: DatabaseStorageInfo | null
  objects: DBObjectRecord[]
}

export interface SizingExportOptions {
  redactHosts?: boolean
}

interface ExportTableRow {
  schema: string
  name: string
  objectType: string
  rowEstimate: number
  totalMB: number
  dataMB: number
  indexMB: number
  lobMB: number
  dataFreeMB: number
}

function buildSortedExportRows(objects: DBObjectRecord[]): ExportTableRow[] {
  return objects
    .filter((o) => !o.parent_object_id)
    .map((o) => {
      const st = parseObjectStorage(o.metadata_json)
      const dataMB = st?.data_mb ?? 0
      const indexMB = st?.index_mb ?? 0
      const lobMB = st?.lob_mb ?? 0
      const dataFreeMB = st?.data_free_mb ?? 0
      const totalMB = (st?.total_mb ?? 0) > 0 ? (st?.total_mb ?? 0) : roundMB(dataMB + indexMB + lobMB)
      return {
        schema: o.schema_name || '',
        name: o.name || '',
        objectType: o.object_type || '',
        rowEstimate: o.row_estimate ?? 0,
        totalMB,
        dataMB,
        indexMB,
        lobMB,
        dataFreeMB,
      }
    })
    .filter((r) => {
      const t = r.objectType.toLowerCase()
      return !((t === 'view' || t === 'synonym') && r.totalMB <= 0)
    })
    .sort((a, b) => {
      if (b.totalMB !== a.totalMB) return b.totalMB - a.totalMB
      if (b.rowEstimate !== a.rowEstimate) return b.rowEstimate - a.rowEstimate
      return `${a.schema}.${a.name}`.localeCompare(`${b.schema}.${b.name}`)
    })
}

export function buildDatabaseSizingCSV(
  input: DatabaseSizingExportInput,
  options?: SizingExportOptions
): string {
  const redact = Boolean(options?.redactHosts)
  const clean = (v: string): string => (redact ? redactHostAndIPs(v, input.serverName) : sanitizeSecretsText(v))
  const srv = redact ? 'HOST_01' : clean(input.serverName)
  const rows = buildSortedExportRows(input.objects)

  const lines: string[] = [
    ['Server', 'Database', 'Schema', 'Object', 'Type', 'Rows_Estimate', 'Total_MB', 'Data_MB', 'Index_MB', 'LOB_TOAST_MB', 'Free_MB']
      .map(escapeCsvCell)
      .join(','),
  ]
  for (const r of rows) {
    lines.push(
      [
        srv,
        clean(input.databaseName),
        clean(r.schema),
        clean(r.name),
        r.objectType,
        String(r.rowEstimate),
        r.totalMB.toFixed(2),
        r.dataMB.toFixed(2),
        r.indexMB.toFixed(2),
        r.lobMB.toFixed(2),
        r.dataFreeMB.toFixed(2),
      ]
        .map(escapeCsvCell)
        .join(',')
    )
  }
  return `\uFEFF${lines.join('\r\n')}\r\n`
}

export function buildDatabaseSizingMarkdown(
  input: DatabaseSizingExportInput,
  options?: SizingExportOptions
): string {
  const redact = Boolean(options?.redactHosts)
  const clean = (v: string): string => (redact ? redactHostAndIPs(v, input.serverName) : sanitizeSecretsText(v))
  const srv = redact ? 'HOST_01' : clean(input.serverName)
  const rows = buildSortedExportRows(input.objects)

  const lines: string[] = [
    `# Storage Sizing: ${escapeMdCell(srv)} / ${escapeMdCell(clean(input.databaseName))}`,
    '',
    `- **Database Total:** ${formatSizeMB(input.databaseSizeMB) || '0 MB'} (${roundMB(input.databaseSizeMB).toFixed(2)} MB)`,
  ]
  if (input.databaseStorage) {
    const parts: string[] = []
    if ((input.databaseStorage.data_mb ?? 0) > 0) parts.push(`Data: ${(input.databaseStorage.data_mb ?? 0).toFixed(2)} MB`)
    if ((input.databaseStorage.index_mb ?? 0) > 0) parts.push(`Indexes: ${(input.databaseStorage.index_mb ?? 0).toFixed(2)} MB`)
    if ((input.databaseStorage.log_mb ?? 0) > 0) parts.push(`Log: ${(input.databaseStorage.log_mb ?? 0).toFixed(2)} MB`)
    if ((input.databaseStorage.data_free_mb ?? 0) > 0) parts.push(`Free: ${(input.databaseStorage.data_free_mb ?? 0).toFixed(2)} MB`)
    if (parts.length > 0) lines.push(`- **Breakdown:** ${parts.join(' · ')}`)
  }
  lines.push('', '| Schema | Object | Type | Rows | Total MB | Data MB | Index MB | LOB/TOAST MB | Free MB |')
  lines.push('| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |')
  for (const r of rows) {
    lines.push(
      `| ${escapeMdCell(clean(r.schema))} | ${escapeMdCell(clean(r.name))} | ${escapeMdCell(r.objectType)} | ${r.rowEstimate} | ${r.totalMB.toFixed(2)} | ${r.dataMB.toFixed(2)} | ${r.indexMB.toFixed(2)} | ${r.lobMB.toFixed(2)} | ${r.dataFreeMB.toFixed(2)} |`
    )
  }
  return `${lines.join('\n')}\n`
}
