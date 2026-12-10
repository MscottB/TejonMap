import type {
  AnnotationRecord,
  CatalogBookmarkRecord,
  CatalogDependencyRecord,
  ColumnRecord,
  DatabaseCatalogView,
  DatabaseRecord,
  DBObjectRecord,
  ForeignKeyRecord,
  LogbookDatabaseDetail,
  LogbookDatabaseSummary,
  LogbookDocumentedColumnItem,
  LogbookDocumentedObjectItem,
  LogbookDocumentedRoutineItem,
  LogbookOverview,
  LogbookSearchHit,
  LogbookSearchRequest,
  RoutineRecord,
  SavedQueryRecord,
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
import { extractMarkerType, type MarkerType } from './markers'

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
  /** Lowercase catalog type of an object node: table, view, materialized_view, synonym... */
  objectType?: string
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

export function isViewObjectType(objectType: string): boolean {
  const type = (objectType || '').toLowerCase()
  return type === 'view' || type === 'materialized_view'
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
    objectType: obj.object_type,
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

export function buildDatabaseNodeFromDetail(
  dbDetail: LogbookDatabaseDetail,
  srv?: ServerView,
  dbRec?: DatabaseRecord
): LogbookNodeSelection {
  if (srv && dbRec) return buildDatabaseNode(srv, dbRec)
  return {
    kind: 'database',
    canonicalKey: dbDetail.canonical_key || `${dbDetail.server_id}/${dbDetail.database_name}`,
    label: `${dbDetail.server_name || dbDetail.server_id} / ${dbDetail.database_name}`,
    serverId: dbDetail.server_id,
    serverName: dbDetail.server_name || dbDetail.server_id,
    databaseId: dbDetail.database_id,
    databaseName: dbDetail.database_name,
    objectId: '',
    schemaName: '',
    objectName: '',
    columnName: '',
  }
}

export function buildObjectNodeFromOverview(
  obj: LogbookDocumentedObjectItem,
  db: LogbookDatabaseDetail
): LogbookNodeSelection {
  return {
    kind: 'object',
    canonicalKey: obj.canonical_key,
    label: `${db.server_name} / ${db.database_name} / ${obj.title}`,
    serverId: db.server_id,
    serverName: db.server_name,
    databaseId: db.database_id,
    databaseName: db.database_name,
    objectId: obj.object_id,
    schemaName: obj.schema_name,
    objectName: obj.object_name,
    columnName: '',
  }
}

export function buildColumnNodeFromOverview(
  col: LogbookDocumentedColumnItem,
  obj: LogbookDocumentedObjectItem,
  db: LogbookDatabaseDetail
): LogbookNodeSelection {
  return {
    kind: 'column',
    canonicalKey: col.canonical_key,
    label: `${db.server_name} / ${db.database_name} / ${obj.title}.${col.column_name}`,
    serverId: db.server_id,
    serverName: db.server_name,
    databaseId: db.database_id,
    databaseName: db.database_name,
    objectId: obj.object_id,
    schemaName: obj.schema_name,
    objectName: obj.object_name,
    columnName: col.column_name,
  }
}

export function buildRoutineNodeFromOverview(
  rt: LogbookDocumentedRoutineItem,
  db: LogbookDatabaseDetail
): LogbookNodeSelection {
  return {
    kind: 'routine',
    canonicalKey: rt.canonical_key,
    label: `${db.server_name} / ${db.database_name} / ${rt.title}`,
    serverId: db.server_id,
    serverName: db.server_name,
    databaseId: db.database_id,
    databaseName: db.database_name,
    objectId: '',
    schemaName: rt.schema_name,
    objectName: rt.routine_name,
    columnName: '',
    routineId: rt.routine_id,
    routineType: rt.routine_type,
    routineSignature: rt.signature,
    routineIsEncrypted: rt.is_encrypted,
  }
}

export function buildFallbackSavedQueryFromHit(hit: LogbookSearchHit): SavedQueryRecord {
  return {
    id: hit.saved_query_id || hit.canonical_key.replace(/^saved_query\|/i, ''),
    server_id: hit.server_id,
    database_id: hit.database_id,
    database_name: hit.database_name,
    title: hit.title,
    description: hit.native_description || '',
    sql_text: '',
    group_name: '',
    tags: [],
    is_favorite: false,
    related_routine_id: '',
    recommended_account: '',
    created_at: hit.updated_at || '',
    updated_at: hit.updated_at || '',
  }
}

export function isEditableKeyboardTarget(target: EventTarget | null): boolean {
  const el = target instanceof HTMLElement ? target : null
  if (!el) return false
  const tag = el.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true
  if (el.isContentEditable) return true
  return Boolean(el.closest('[contenteditable="true"], [contenteditable=""]'))
}

export interface LogbookHubFilterState {
  query: string
  serverId: string
  databaseId: string
  kinds: string[]
  marker: string
  onlyDocumented: boolean
  docStatus: string
  hasDependencies: boolean
  schemaName: string
  dataType: string
  matchIn: string[]
  sortBy: string
  offset: number
}

export function buildLogbookSearchRequest(
  f: LogbookHubFilterState,
  limit = 50,
  offset = f.offset
): LogbookSearchRequest {
  const docStatus = f.docStatus && f.docStatus !== 'all' ? f.docStatus : f.onlyDocumented ? 'documented' : 'all'
  return {
    query: f.query.trim(),
    server_id: f.serverId,
    database_id: f.databaseId,
    kinds: [...f.kinds],
    doc_status: docStatus,
    marker: f.marker || 'all',
    has_dependencies: f.hasDependencies,
    schema_name: f.schemaName.trim(),
    data_type: f.dataType.trim(),
    match_in: [...f.matchIn],
    sort_by: f.sortBy || 'relevance',
    limit,
    offset,
  }
}

export function collectSchemasFromCatalogMap(catalogByDb: Record<string, DatabaseCatalogView>): string[] {
  const set = new Set<string>()
  for (const cat of Object.values(catalogByDb)) {
    for (const obj of cat.objects ?? []) if (obj.schema_name) set.add(obj.schema_name)
    for (const rt of cat.routines ?? []) if (rt.schema_name) set.add(rt.schema_name)
  }
  return Array.from(set).sort((a, b) => a.localeCompare(b))
}

export function findBestAnnotationNote(
  annotations: AnnotationRecord[],
  kind: string,
  canonicalKey: string
): string {
  const normKind = kind.toLowerCase()
  const normKey = canonicalKey.toLowerCase()
  const matches = annotations.filter(
    (a) => a.target_kind.toLowerCase() === normKind && a.target_key.toLowerCase() === normKey
  )
  return (matches.find((a) => a.source !== 'ai_draft') ?? matches[0])?.notes ?? ''
}

export function clearIncompatibleTreeFilters(
  f: LogbookHubFilterState,
  node: LogbookNodeSelection,
  annotations: AnnotationRecord[],
  dependencies: CatalogDependencyRecord[],
  bookmarks: CatalogBookmarkRecord[]
): void {
  if (f.serverId && node.serverId && f.serverId !== node.serverId) {
    f.serverId = ''
    f.databaseId = ''
  }
  if (f.databaseId && node.databaseId && f.databaseId !== node.databaseId) f.databaseId = ''
  const needle = f.query.trim().toLowerCase()
  if (needle && !node.label.toLowerCase().includes(needle) && !node.canonicalKey.toLowerCase().includes(needle)) {
    f.query = ''
  }
  if (f.docStatus === 'undocumented' && hasHumanOrDraftNote(annotations, node.kind, node.canonicalKey)) {
    f.docStatus = 'all'
    f.onlyDocumented = false
  }
  if (
    f.hasDependencies &&
    !dependencies.some(
      (d) => d.source_kind.toLowerCase() === node.kind && d.source_key.toLowerCase() === node.canonicalKey.toLowerCase()
    )
  ) {
    f.hasDependencies = false
  }
  if (f.marker && f.marker !== 'all') {
    const markerIds: Record<LogbookNodeSelection['kind'], string> = {
      object: node.objectId,
      routine: node.routineId || '',
      database: node.databaseId,
      server: node.serverId,
      column: node.canonicalKey,
    }
    const targetId = markerIds[node.kind].toLowerCase()
    const bm = bookmarks.find((b) => b.target_kind.toLowerCase() === node.kind && b.target_id.toLowerCase() === targetId)
    const tier = bm ? extractMarkerType(bm.tags) : ''
    if ((f.marker === 'any' && !tier) || (f.marker !== 'any' && tier !== f.marker)) f.marker = 'all'
  }
}

export function createDefaultLogbookFilters(): LogbookHubFilterState {
  return {
    query: '',
    serverId: '',
    databaseId: '',
    kinds: [],
    marker: 'all',
    onlyDocumented: false,
    docStatus: 'all',
    hasDependencies: false,
    schemaName: '',
    dataType: '',
    matchIn: [],
    sortBy: 'relevance',
    offset: 0,
  }
}

export function hasActiveSemanticFilters(f: LogbookHubFilterState): boolean {
  return Boolean(
    f.query.trim() ||
      f.kinds.length > 0 ||
      (f.marker && f.marker !== 'all') ||
      f.onlyDocumented ||
      (f.docStatus && f.docStatus !== 'all') ||
      f.hasDependencies ||
      f.schemaName.trim() ||
      f.dataType.trim() ||
      f.matchIn.length > 0 ||
      (f.sortBy && f.sortBy !== 'relevance')
  )
}

export function applyOnlyDocumentedToggle(f: LogbookHubFilterState, next: boolean): void {
  f.onlyDocumented = next
  if (next) {
    if (f.docStatus === 'all' || f.docStatus === 'undocumented') f.docStatus = 'documented'
  } else if (f.docStatus === 'documented') {
    f.docStatus = 'all'
  }
}

export function resetFiltersForUndocumented(
  f: LogbookHubFilterState,
  payload: { databaseId: string; kinds: string[]; docStatus: string },
  ov: LogbookOverview | null
): void {
  const dbRef =
    ov?.active_database?.database_id === payload.databaseId
      ? ov.active_database
      : ov?.databases.find((d) => d.database_id === payload.databaseId)
  Object.assign(f, createDefaultLogbookFilters(), {
    serverId: f.serverId ? (dbRef?.server_id ?? '') : '',
    databaseId: payload.databaseId,
    kinds: [...payload.kinds],
    docStatus: payload.docStatus || 'undocumented',
    onlyDocumented: false,
  })
}

export function syncScopeFiltersForDb(f: LogbookHubFilterState, databaseId: string, serverId?: string): void {
  if (f.serverId && serverId && f.serverId !== serverId) f.serverId = ''
  if (f.databaseId && f.databaseId !== databaseId) f.databaseId = databaseId
}

export function pruneStaleScopeFilters(
  f: LogbookHubFilterState,
  activeDbId: string,
  servers: ServerView[],
  ovDbs: LogbookDatabaseSummary[] | null
): { activeDbId: string; cleared: boolean } {
  let cleared = false
  let nextActiveDbId = activeDbId
  if (f.serverId && !servers.some((s) => s.id === f.serverId)) {
    f.serverId = ''
    f.databaseId = ''
    cleared = true
  }
  if (ovDbs) {
    if (f.databaseId && !ovDbs.some((d) => d.database_id === f.databaseId)) {
      f.databaseId = ''
      cleared = true
    }
    if (nextActiveDbId && !ovDbs.some((d) => d.database_id === nextActiveDbId)) {
      nextActiveDbId = ''
      cleared = true
    }
  }
  return { activeDbId: nextActiveDbId, cleared }
}

export function resolveSelectedColumnMeta(
  node: LogbookNodeSelection | null,
  columnsByObj: Record<string, ColumnRecord[]>
): ColumnRecord | null {
  if (!node || node.kind !== 'column' || !node.objectId) return null
  const needle = node.columnName.trim().toLowerCase()
  return (columnsByObj[node.objectId] ?? []).find((c) => c.name.trim().toLowerCase() === needle) ?? null
}

export function buildColumnSelectionFromObject(
  cur: LogbookNodeSelection,
  colName: string,
  srv?: ServerView,
  db?: DatabaseRecord,
  obj?: DBObjectRecord
): LogbookNodeSelection {
  if (srv && db && obj) return buildColumnNode(srv, db, obj, colName)
  const qName = qualifiedObjectName(cur.schemaName, cur.objectName)
  return {
    ...cur,
    kind: 'column',
    canonicalKey: `${cur.serverId}/${cur.databaseName}/${qName}.${colName}`,
    label: `${cur.serverName} / ${cur.databaseName} / ${qName}.${colName}`,
    columnName: colName,
    foreignKeys: undefined,
  }
}
