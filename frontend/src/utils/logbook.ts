import type {
  AnnotationRecord,
  CatalogDependencyRecord,
  DatabaseRecord,
  DBObjectRecord,
  ForeignKeyRecord,
  RoutineRecord,
  ServerView,
} from '../types/api'
import { annotationKeyRoutine, parseAnnotationKey } from './annotations'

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

export function formatDependencyTargetLabel(
  dep: CatalogDependencyRecord,
  servers: ServerView[]
): string {
  const kind = dep.target_kind.toLowerCase()
  if (kind === 'external') return dep.target_key
  const parsed = parseAnnotationKey(kind, dep.target_key)
  if (!parsed) return dep.target_key
  const srv = servers.find((s) => s.id === parsed.serverId)
  const parts = [srv?.name || parsed.serverId]
  if (parsed.databaseName) parts.push(parsed.databaseName)
  if (parsed.objectOrRoutine) {
    const qObj = parsed.schemaName ? `${parsed.schemaName}.${parsed.objectOrRoutine}` : parsed.objectOrRoutine
    parts.push(parsed.columnName ? `${qObj}.${parsed.columnName}` : qObj)
  }
  return parts.join(' / ')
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
