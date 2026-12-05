import type {
  AnnotationRecord,
  CatalogDependencyRecord,
  DatabaseRecord,
  DBObjectRecord,
  ForeignKeyRecord,
  LogbookSearchHit,
  RoutineRecord,
  ServerView,
} from '../types/api'
import {
  annotationKeyColumn,
  annotationKeyDatabase,
  annotationKeyObject,
  annotationKeyRoutine,
  annotationKeyServer,
  parseAnnotationKey,
  qualifiedObjectName,
} from './annotations'
import type { MarkerType } from './markers'

export interface LogbookTreeExternalFilters {
  searchText: string
  withoutDescOnly: boolean
  withDepsOnly: boolean
  markerFilter: 'all' | 'any' | MarkerType
}

export interface LogbookNodeSelection {
  kind: 'server' | 'database' | 'object' | 'routine' | 'column'
  canonicalKey: string
  label: string
  serverId: string
  serverName: string
  databaseId: string
  databaseName: string
  objectId: string
  schemaName: string
  objectName: string
  columnName: string
  routineId?: string
  routineType?: string
  routineSignature?: string
  routineDefinition?: string
  routineIsEncrypted?: boolean
  foreignKeys?: ForeignKeyRecord[]
}

export interface AnswerSegment {
  type: 'text' | 'sql'
  lang: string
  text: string
}

/** Splits an AI markdown answer into plain text and fenced code blocks without HTML parsing. */
export function parseAnswerSegments(raw: string): AnswerSegment[] {
  if (!raw) return []
  const segments: AnswerSegment[] = []
  const fenceRe = /```([a-zA-Z0-9_-]*)\r?\n([\s\S]*?)```/g
  let lastIndex = 0
  let match: RegExpExecArray | null
  while ((match = fenceRe.exec(raw)) !== null) {
    if (match.index > lastIndex) {
      const before = raw.slice(lastIndex, match.index).trim()
      if (before) segments.push({ type: 'text', lang: '', text: before })
    }
    const lang = (match[1] || 'sql').trim().toLowerCase()
    const code = (match[2] || '').trim()
    if (code) {
      segments.push({ type: 'sql', lang, text: code })
    }
    lastIndex = match.index + match[0].length
  }
  if (lastIndex < raw.length) {
    const tail = raw.slice(lastIndex).trim()
    if (tail) segments.push({ type: 'text', lang: '', text: tail })
  }
  return segments
}

export function formatDependencyEndpointLabel(
  kind: string,
  key: string,
  servers: ServerView[]
): string {
  const normKind = kind.trim().toLowerCase()
  if (normKind === 'external') return key
  const parsed = parseAnnotationKey(normKind, key)
  if (!parsed) return key
  const srv = servers.find((s) => s.id === parsed.serverId)
  const parts = [srv?.name || parsed.serverId]
  if (parsed.databaseName) parts.push(parsed.databaseName)
  if (parsed.objectOrRoutine) {
    const qObj = parsed.schemaName ? `${parsed.schemaName}.${parsed.objectOrRoutine}` : parsed.objectOrRoutine
    parts.push(parsed.columnName ? `${qObj}.${parsed.columnName}` : qObj)
  }
  return parts.join(' / ')
}

export function formatDependencyTargetLabel(
  dep: CatalogDependencyRecord,
  servers: ServerView[]
): string {
  return formatDependencyEndpointLabel(dep.target_kind, dep.target_key, servers)
}

export function formatDependencySourceLabel(
  dep: CatalogDependencyRecord,
  servers: ServerView[]
): string {
  return formatDependencyEndpointLabel(dep.source_kind, dep.source_key, servers)
}

export function buildServerNode(srv: ServerView): LogbookNodeSelection {
  return {
    kind: 'server',
    canonicalKey: srv.id.trim(),
    label: srv.name,
    serverId: srv.id,
    serverName: srv.name,
    databaseId: '',
    databaseName: '',
    objectId: '',
    schemaName: '',
    objectName: '',
    columnName: '',
  }
}

export function buildDatabaseNode(srv: ServerView, db: DatabaseRecord): LogbookNodeSelection {
  return {
    kind: 'database',
    canonicalKey: `${srv.id.trim()}/${db.name.trim()}`,
    label: `${srv.name} / ${db.name}`,
    serverId: srv.id,
    serverName: srv.name,
    databaseId: db.id,
    databaseName: db.name,
    objectId: '',
    schemaName: '',
    objectName: '',
    columnName: '',
  }
}

export function buildObjectNode(
  srv: ServerView,
  db: DatabaseRecord,
  obj: DBObjectRecord,
  foreignKeys?: ForeignKeyRecord[]
): LogbookNodeSelection {
  const qName = obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name
  return {
    kind: 'object',
    canonicalKey: `${srv.id.trim()}/${db.name.trim()}/${qName}`,
    label: `${srv.name} / ${db.name} / ${qName}`,
    serverId: srv.id,
    serverName: srv.name,
    databaseId: db.id,
    databaseName: db.name,
    objectId: obj.id,
    schemaName: obj.schema_name,
    objectName: obj.name,
    columnName: '',
    foreignKeys,
  }
}

export function buildColumnNode(
  srv: ServerView,
  db: DatabaseRecord,
  obj: DBObjectRecord,
  colName: string
): LogbookNodeSelection {
  const qName = obj.schema_name ? `${obj.schema_name}.${obj.name}` : obj.name
  return {
    kind: 'column',
    canonicalKey: `${srv.id.trim()}/${db.name.trim()}/${qName}.${colName.trim()}`,
    label: `${srv.name} / ${db.name} / ${qName}.${colName}`,
    serverId: srv.id,
    serverName: srv.name,
    databaseId: db.id,
    databaseName: db.name,
    objectId: obj.id,
    schemaName: obj.schema_name,
    objectName: obj.name,
    columnName: colName,
  }
}

export function buildRoutineNode(
  srv: ServerView,
  db: DatabaseRecord,
  rt: RoutineRecord
): LogbookNodeSelection {
  const qName = rt.schema_name ? `${rt.schema_name}.${rt.name}` : rt.name
  return {
    kind: 'routine',
    canonicalKey: annotationKeyRoutine(srv.id, db.name, rt.schema_name, rt.name),
    label: `${srv.name} / ${db.name} / ${qName}`,
    serverId: srv.id,
    serverName: srv.name,
    databaseId: db.id,
    databaseName: db.name,
    objectId: '',
    schemaName: rt.schema_name,
    objectName: rt.name,
    columnName: '',
    routineId: rt.id,
    routineType: rt.routine_type,
    routineSignature: rt.signature,
    routineDefinition: rt.definition,
    routineIsEncrypted: rt.is_encrypted,
  }
}

export function buildSelectionFromSearchHit(
  hit: LogbookSearchHit,
  foreignKeys?: ForeignKeyRecord[],
  routineDetail?: RoutineRecord
): LogbookNodeSelection | null {
  const kind = hit.kind.trim().toLowerCase()
  const serverName = hit.server_name || hit.server_id
  if (kind === 'server') {
    return {
      kind: 'server',
      canonicalKey: hit.canonical_key || annotationKeyServer(hit.server_id),
      label: hit.breadcrumb || hit.title || serverName,
      serverId: hit.server_id,
      serverName,
      databaseId: '',
      databaseName: '',
      objectId: '',
      schemaName: '',
      objectName: '',
      columnName: '',
    }
  }
  if (kind === 'database') {
    const dbName = hit.database_name || hit.title
    return {
      kind: 'database',
      canonicalKey: hit.canonical_key || annotationKeyDatabase(hit.server_id, dbName),
      label: hit.breadcrumb || [serverName, dbName].filter(Boolean).join(' / '),
      serverId: hit.server_id,
      serverName,
      databaseId: hit.database_id,
      databaseName: dbName,
      objectId: '',
      schemaName: '',
      objectName: '',
      columnName: '',
    }
  }
  if (kind === 'object') {
    const qName = qualifiedObjectName(hit.schema_name, hit.object_name) || hit.title
    return {
      kind: 'object',
      canonicalKey:
        hit.canonical_key || annotationKeyObject(hit.server_id, hit.database_name, hit.schema_name, hit.object_name),
      label: hit.breadcrumb || [serverName, hit.database_name, qName].filter(Boolean).join(' / '),
      serverId: hit.server_id,
      serverName,
      databaseId: hit.database_id,
      databaseName: hit.database_name,
      objectId: hit.object_id,
      schemaName: hit.schema_name,
      objectName: hit.object_name,
      columnName: '',
      foreignKeys,
    }
  }
  if (kind === 'column') {
    const qObj = qualifiedObjectName(hit.schema_name, hit.object_name)
    const qCol = qObj ? `${qObj}.${hit.column_name}` : hit.column_name || hit.title
    return {
      kind: 'column',
      canonicalKey:
        hit.canonical_key ||
        annotationKeyColumn(hit.server_id, hit.database_name, hit.schema_name, hit.object_name, hit.column_name),
      label: hit.breadcrumb || [serverName, hit.database_name, qCol].filter(Boolean).join(' / '),
      serverId: hit.server_id,
      serverName,
      databaseId: hit.database_id,
      databaseName: hit.database_name,
      objectId: hit.object_id,
      schemaName: hit.schema_name,
      objectName: hit.object_name,
      columnName: hit.column_name,
    }
  }
  if (kind === 'routine') {
    const schemaName = routineDetail?.schema_name ?? hit.schema_name
    const objectName = routineDetail?.name ?? hit.object_name
    const qName = qualifiedObjectName(schemaName, objectName) || hit.title
    return {
      kind: 'routine',
      canonicalKey:
        hit.canonical_key || annotationKeyRoutine(hit.server_id, hit.database_name, schemaName, objectName),
      label: hit.breadcrumb || [serverName, hit.database_name, qName].filter(Boolean).join(' / '),
      serverId: hit.server_id,
      serverName,
      databaseId: hit.database_id,
      databaseName: hit.database_name,
      objectId: '',
      schemaName,
      objectName,
      columnName: '',
      routineId: hit.routine_id || routineDetail?.id || '',
      routineType: routineDetail?.routine_type ?? hit.routine_type,
      routineSignature: routineDetail?.signature ?? '',
      routineDefinition: routineDetail?.definition ?? '',
      routineIsEncrypted: routineDetail?.is_encrypted ?? false,
    }
  }
  return null
}

export function hasHumanOrDraftNote(
  annotations: AnnotationRecord[],
  kind: string,
  canonicalKey: string
): boolean {
  const normKind = kind.toLowerCase()
  const normKey = canonicalKey.toLowerCase()
  return annotations.some(
    (a) =>
      a.target_kind.toLowerCase() === normKind &&
      a.target_key.toLowerCase() === normKey &&
      a.notes.trim().length > 0
  )
}
