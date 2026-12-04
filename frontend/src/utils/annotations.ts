import type { AnnotationRecord, ObjectDetail } from '../types/api'

function joinScopedKey(sep: string, ...parts: string[]): string {
  const cleaned = parts.map((p) => p.trim())
  if (cleaned.some((p) => !p)) return ''
  return cleaned.join(sep)
}

export function qualifiedObjectName(schemaName: string, name: string): string {
  const s = schemaName.trim()
  const n = name.trim()
  if (!s) return n
  if (!n) return s
  return `${s}.${n}`
}

export function annotationKeyServer(serverId: string): string {
  return serverId.trim()
}

export function annotationKeyDatabase(serverId: string, dbName: string): string {
  return joinScopedKey('/', serverId, dbName)
}

export function annotationKeyObject(
  serverId: string,
  dbName: string,
  schemaName: string,
  objName: string
): string {
  return joinScopedKey('/', serverId, dbName, qualifiedObjectName(schemaName, objName))
}

export function annotationKeyColumn(
  serverId: string,
  dbName: string,
  schemaName: string,
  objName: string,
  colName: string
): string {
  const base = annotationKeyObject(serverId, dbName, schemaName, objName)
  const col = colName.trim()
  if (!base || !col) return ''
  return `${base}.${col}`
}

export function annotationKeyRoutine(
  serverId: string,
  dbName: string,
  schemaName: string,
  routineName: string
): string {
  return joinScopedKey('/', serverId, dbName, qualifiedObjectName(schemaName, routineName))
}

export interface ParsedAnnotationKey {
  serverId: string
  databaseName: string
  schemaName: string
  objectOrRoutine: string
  columnName: string
}

function splitSchemaObject(segs: string[]): [string, string] {
  if (segs.length === 0) return ['', '']
  if (segs.length === 1) return ['', segs[0] ?? '']
  return [segs[segs.length - 2] ?? '', segs[segs.length - 1] ?? '']
}

export function parseAnnotationKey(kind: string, key: string): ParsedAnnotationKey | null {
  const k = kind.trim().toLowerCase()
  const raw = key.trim()
  if (!raw) return null

  if (k === 'server') {
    if (raw.includes('/')) return null
    return { serverId: raw, databaseName: '', schemaName: '', objectOrRoutine: '', columnName: '' }
  }

  const slashParts = raw.split('/')
  if (k === 'database') {
    if (slashParts.length !== 2) return null
    const serverId = (slashParts[0] ?? '').trim()
    const databaseName = (slashParts[1] ?? '').trim()
    if (!serverId || !databaseName) return null
    return { serverId, databaseName, schemaName: '', objectOrRoutine: '', columnName: '' }
  }

  if (k === 'object' || k === 'routine' || k === 'column') {
    if (slashParts.length < 3) return null
    const serverId = (slashParts[0] ?? '').trim()
    const databaseName = (slashParts[1] ?? '').trim()
    if (!serverId || !databaseName) return null
    const rest = slashParts
      .slice(2)
      .join('.')
      .split('.')
      .map((s) => s.trim())
      .filter(Boolean)
    if (k === 'column') {
      if (rest.length < 2) return null
      const columnName = rest[rest.length - 1] ?? ''
      const [schemaName, objectOrRoutine] = splitSchemaObject(rest.slice(0, -1))
      if (!objectOrRoutine || !columnName) return null
      return { serverId, databaseName, schemaName, objectOrRoutine, columnName }
    }
    const [schemaName, objectOrRoutine] = splitSchemaObject(rest)
    if (!objectOrRoutine) return null
    return { serverId, databaseName, schemaName, objectOrRoutine, columnName: '' }
  }

  return null
}

export function scopedObjectKeys(objDetail: ObjectDetail): string[] {
  const qName = qualifiedObjectName(objDetail.object.schema_name, objDetail.object.name)
  const canonical =
    objDetail.annotation_key?.trim() ||
    annotationKeyObject(objDetail.server.id, objDetail.database.name, objDetail.object.schema_name, objDetail.object.name)
  const candidates = [
    objDetail.object.id,
    canonical,
    joinScopedKey('/', objDetail.server.id, objDetail.database.id, qName),
    joinScopedKey('/', objDetail.server.name, objDetail.database.name, qName),
  ]
  if (objDetail.object.schema_name) {
    candidates.push(
      joinScopedKey('/', objDetail.server.id, objDetail.database.name, objDetail.object.schema_name, objDetail.object.name),
      joinScopedKey('/', objDetail.server.id, objDetail.database.id, objDetail.object.schema_name, objDetail.object.name),
      joinScopedKey('/', objDetail.server.name, objDetail.database.name, objDetail.object.schema_name, objDetail.object.name)
    )
  }
  return Array.from(new Set(candidates.filter(Boolean).map((k) => k.toLowerCase())))
}

export function filterObjectAnnotations(objDetail: ObjectDetail): AnnotationRecord[] {
  const objKeys = new Set(scopedObjectKeys(objDetail))
  const colIds = new Set(objDetail.columns.map((c) => c.id.toLowerCase()).filter(Boolean))
  const colBackendKeys = new Set(
    Object.values(objDetail.column_annotation_keys ?? {})
      .map((v) => v.trim().toLowerCase())
      .filter(Boolean)
  )
  const colPrefixes = Array.from(objKeys).flatMap((base) => [`${base}.`, `${base}/`])

  return objDetail.annotations.filter((ann) => {
    const kind = ann.target_kind.toLowerCase()
    const key = ann.target_key.toLowerCase()
    if (kind === 'object') {
      return objKeys.has(key)
    }
    if (kind === 'column') {
      if (colIds.has(key) || colBackendKeys.has(key)) return true
      return colPrefixes.some((prefix) => key.startsWith(prefix) && key.length > prefix.length)
    }
    return false
  })
}

export function findScopedColumnAnnotation(
  objDetail: ObjectDetail,
  scopedAnns: AnnotationRecord[],
  colName: string
): AnnotationRecord | undefined {
  if (!colName) return undefined
  const normCol = colName.toLowerCase()
  const colRecord = objDetail.columns.find((c) => c.name.toLowerCase() === normCol)
  const colIdLower = colRecord?.id.toLowerCase() ?? ''
  const backendKey = objDetail.column_annotation_keys?.[colName]?.toLowerCase() ?? ''
  const scopedBases = scopedObjectKeys(objDetail)
  const expectedKeys = new Set<string>(
    scopedBases.flatMap((base) => [`${base}.${normCol}`, `${base}/${normCol}`])
  )
  if (colIdLower) {
    expectedKeys.add(colIdLower)
  }
  if (backendKey) {
    expectedKeys.add(backendKey)
  }
  return scopedAnns.find(
    (a) => a.target_kind.toLowerCase() === 'column' && expectedKeys.has(a.target_key.toLowerCase())
  )
}

export function matchesParsedTarget(
  hit: { server_id: string; database_name: string; schema_name: string; name: string },
  parsed: ParsedAnnotationKey
): boolean {
  if (hit.server_id !== parsed.serverId) return false
  if (hit.database_name.toLowerCase() !== parsed.databaseName.toLowerCase()) return false
  if (hit.name.toLowerCase() !== parsed.objectOrRoutine.toLowerCase()) return false
  if (parsed.schemaName && hit.schema_name.toLowerCase() !== parsed.schemaName.toLowerCase()) {
    return false
  }
  return true
}

export function mergeAnnotationRecord(
  list: AnnotationRecord[],
  saved: AnnotationRecord
): AnnotationRecord[] {
  const isSame = (a: AnnotationRecord) =>
    a.id === saved.id ||
    (a.target_kind.toLowerCase() === saved.target_kind.toLowerCase() &&
      a.target_key.toLowerCase() === saved.target_key.toLowerCase())
  return list.some(isSame) ? list.map((a) => (isSame(a) ? saved : a)) : [...list, saved]
}
