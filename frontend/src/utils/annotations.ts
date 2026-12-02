import type { AnnotationRecord, ObjectDetail } from '../types/api'

function joinScopedKey(sep: string, ...parts: string[]): string {
  const cleaned = parts.map((p) => p.trim())
  if (cleaned.some((p) => !p)) return ''
  return cleaned.join(sep)
}

export function scopedObjectKeys(objDetail: ObjectDetail): string[] {
  const qName = objDetail.object.schema_name
    ? `${objDetail.object.schema_name}.${objDetail.object.name}`
    : objDetail.object.name
  const candidates = [
    objDetail.object.id,
    joinScopedKey('/', objDetail.server.id, objDetail.database.name, qName),
    joinScopedKey('/', objDetail.server.id, objDetail.database.id, qName),
    joinScopedKey('/', objDetail.server.name, objDetail.database.name, qName),
    joinScopedKey('/', objDetail.database.name, qName),
    joinScopedKey('.', objDetail.database.name, qName),
  ]
  if (objDetail.object.schema_name) {
    candidates.push(
      joinScopedKey('/', objDetail.server.id, objDetail.database.name, objDetail.object.schema_name, objDetail.object.name),
      joinScopedKey('/', objDetail.server.id, objDetail.database.id, objDetail.object.schema_name, objDetail.object.name),
      joinScopedKey('/', objDetail.server.name, objDetail.database.name, objDetail.object.schema_name, objDetail.object.name),
      joinScopedKey('/', objDetail.database.name, objDetail.object.schema_name, objDetail.object.name)
    )
  }
  return Array.from(new Set(candidates.filter(Boolean).map((k) => k.toLowerCase())))
}

export function filterObjectAnnotations(objDetail: ObjectDetail): AnnotationRecord[] {
  const objKeys = new Set(scopedObjectKeys(objDetail))
  const colIds = new Set(objDetail.columns.map((c) => c.id.toLowerCase()).filter(Boolean))
  const colPrefixes = Array.from(objKeys).flatMap((base) => [`${base}.`, `${base}/`])

  return objDetail.annotations.filter((ann) => {
    const kind = ann.target_kind.toLowerCase()
    const key = ann.target_key.toLowerCase()
    if (kind === 'object') {
      return objKeys.has(key)
    }
    if (kind === 'column') {
      if (colIds.has(key)) return true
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
  const scopedBases = scopedObjectKeys(objDetail)
  const expectedKeys = new Set<string>(
    scopedBases.flatMap((base) => [`${base}.${normCol}`, `${base}/${normCol}`])
  )
  if (colIdLower) {
    expectedKeys.add(colIdLower)
  }
  return scopedAnns.find(
    (a) => a.target_kind.toLowerCase() === 'column' && expectedKeys.has(a.target_key.toLowerCase())
  )
}
