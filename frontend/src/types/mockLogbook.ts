import type {
  AnnotationRecord,
  CatalogBookmarkRecord,
  CatalogDependencyRecord,
  DatabaseRecord,
  LogbookDatabaseDetail,
  LogbookDatabaseSummary,
  LogbookDependencySummary,
  LogbookHighlightSegment,
  LogbookOverview,
  LogbookSearchHit,
  LogbookSearchRequest,
  LogbookSearchResult,
  SavedQueryRecord,
  ServerView,
} from './models'
import { dbStatusBilingualTerms, extractDatabaseStatus } from '../utils/dbStatus'
import { extractMarkerType } from '../utils/markers'

export interface MockLogbookState {
  servers: ServerView[]
  databases: DatabaseRecord[]
  annotations: AnnotationRecord[]
  dependencies: CatalogDependencyRecord[]
  bookmarks: CatalogBookmarkRecord[]
  savedQueries: SavedQueryRecord[]
}

interface MockSearchDoc {
  hit: LogbookSearchHit
  fields: Record<string, string>
}

export function foldMockText(raw: string): string {
  return raw.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase()
}

function parseMockSearchTerms(raw: string): { terms: string[]; hasQuoted: boolean } {
  const terms: string[] = []
  let hasQuoted = false
  const re = /"([^"]+)"|(\S+)/g
  let m: RegExpExecArray | null
  while ((m = re.exec(raw.trim())) !== null) {
    if (m[1]) hasQuoted = true
    const clean = foldMockText((m[1] ?? m[2] ?? '').trim())
    if (clean && !terms.includes(clean)) terms.push(clean)
  }
  return { terms, hasQuoted }
}

function buildMockSnippet(text: string, terms: string[]): LogbookHighlightSegment[] {
  const chars = Array.from(text.trim())
  if (chars.length === 0 || terms.length === 0) return []
  let folded = ''
  const posMap: number[] = []
  chars.forEach((ch, idx) => {
    const f = foldMockText(ch)
    for (let i = 0; i < f.length; i++) {
      folded += f[i]
      posMap.push(idx)
    }
  })

  const spans: Array<[number, number]> = []
  for (const term of terms) {
    let at = 0
    while ((at = folded.indexOf(term, at)) !== -1) {
      const start = posMap[at] ?? 0
      const end = (posMap[at + term.length - 1] ?? start) + 1
      spans.push([start, end])
      at += term.length
    }
  }
  if (spans.length === 0) return []
  spans.sort((a, b) => a[0] - b[0] || b[1] - a[1])

  const merged: Array<[number, number]> = []
  for (const sp of spans) {
    const last = merged[merged.length - 1]
    if (!last || sp[0] > last[1]) merged.push([...sp])
    else if (sp[1] > last[1]) last[1] = sp[1]
  }

  const firstSpan = merged[0]
  if (!firstSpan) return []
  const winStart = chars.length > 180 ? Math.max(0, firstSpan[0] - 40) : 0
  const winEnd = Math.min(chars.length, winStart + 180)
  const segments: LogbookHighlightSegment[] = []
  let cur = winStart
  for (const [s, e] of merged) {
    if (e <= winStart || s >= winEnd) continue
    const cs = Math.max(winStart, s)
    const ce = Math.min(winEnd, e)
    if (cs > cur) {
      segments.push({ text: `${cur === winStart && winStart > 0 ? '...' : ''}${chars.slice(cur, cs).join('')}`, match: false })
    } else if (cur === winStart && winStart > 0) {
      segments.push({ text: '...', match: false })
    }
    segments.push({ text: chars.slice(cs, ce).join(''), match: true })
    cur = ce
  }
  if (cur < winEnd) segments.push({ text: `${chars.slice(cur, winEnd).join('')}${winEnd < chars.length ? '...' : ''}`, match: false })
  else if (winEnd < chars.length) segments.push({ text: '...', match: false })
  return segments
}

function findEntityAnnotations(state: MockLogbookState, kind: string, key: string): AnnotationRecord[] {
  return state.annotations.filter(
    (a) => a.target_kind.toLowerCase() === kind && a.target_key.toLowerCase() === key.toLowerCase()
  )
}

function findEntityMarker(state: MockLogbookState, kind: string, ...ids: string[]): string {
  const bm = state.bookmarks.find(
    (b) => b.target_kind.toLowerCase() === kind && ids.some((id) => id && b.target_id.toLowerCase() === id.toLowerCase())
  )
  return bm ? extractMarkerType(bm.tags) : ''
}

function findEntityDBStatus(state: MockLogbookState, kind: string, ...ids: string[]): string {
  if (kind !== 'database') return ''
  const bm = state.bookmarks.find(
    (b) => b.target_kind.toLowerCase() === kind && ids.some((id) => id && b.target_id.toLowerCase() === id.toLowerCase())
  )
  return bm ? extractDatabaseStatus(bm.tags) : ''
}

function listEntityDeps(state: MockLogbookState, kind: string, key: string, incoming: boolean): LogbookDependencySummary[] {
  return state.dependencies
    .filter((d) =>
      incoming
        ? d.target_kind.toLowerCase() === kind && d.target_key.toLowerCase() === key.toLowerCase()
        : d.source_kind.toLowerCase() === kind && d.source_key.toLowerCase() === key.toLowerCase()
    )
    .map((d) => ({
      id: d.id,
      source_kind: d.source_kind,
      source_key: d.source_key,
      source_label: d.source_key,
      target_kind: d.target_kind,
      target_key: d.target_key,
      target_label: d.target_key,
      is_external: d.target_kind.toLowerCase() === 'external',
      notes: d.notes,
      updated_at: d.updated_at,
    }))
}

function makeMockHit(overrides: Partial<LogbookSearchHit>): LogbookSearchHit {
  return {
    kind: 'server',
    canonical_key: '',
    title: '',
    breadcrumb: '',
    server_id: '',
    server_name: '',
    database_id: '',
    database_name: '',
    object_id: '',
    schema_name: '',
    object_name: '',
    column_name: '',
    routine_id: '',
    routine_type: '',
    saved_query_id: '',
    data_type: '',
    doc_status: 'undocumented',
    has_human_note: false,
    has_ai_draft: false,
    human_note_preview: '',
    native_description: '',
    marker: '',
    db_status: '',
    outgoing_dep_count: 0,
    incoming_dep_count: 0,
    updated_at: '',
    matched_fields: [],
    snippet_field: '',
    snippet_segments: [],
    score: 0,
    ...overrides,
  }
}

function buildCatalogDoc(
  state: MockLogbookState,
  kind: 'server' | 'database',
  key: string,
  entityId: string,
  meta: Partial<LogbookSearchHit>
): MockSearchDoc {
  const anns = findEntityAnnotations(state, kind, key)
  const human = anns.find((a) => a.source !== 'ai_draft')?.notes.trim() ?? ''
  const drafts = anns.filter((a) => a.source === 'ai_draft' && a.notes.trim())
  const marker = findEntityMarker(state, kind, entityId, key)
  const dbStatus = findEntityDBStatus(state, kind, entityId, key)
  const outDeps = listEntityDeps(state, kind, key, false)
  const inDeps = listEntityDeps(state, kind, key, true)
  const documented = Boolean(human || drafts.length || marker || dbStatus || outDeps.length || inDeps.length)
  return {
    hit: makeMockHit({
      ...meta,
      kind,
      canonical_key: key,
      doc_status: documented ? 'documented' : 'undocumented',
      has_human_note: Boolean(human),
      has_ai_draft: drafts.length > 0,
      human_note_preview: human.slice(0, 240),
      marker,
      db_status: dbStatus,
      outgoing_dep_count: outDeps.length,
      incoming_dep_count: inDeps.length,
      updated_at: anns[0]?.updated_at || meta.updated_at || '',
    }),
    fields: {
      human_note: human,
      ai_draft: drafts.map((d) => d.notes).join('\n'),
      dependency: [...outDeps, ...inDeps].map((d) => `${d.target_label} ${d.notes}`).join(' '),
      marker: [marker, dbStatusBilingualTerms(dbStatus as Parameters<typeof dbStatusBilingualTerms>[0])].filter(Boolean).join(' '),
      name: meta.title ?? '',
    },
  }
}

function buildMockDocs(state: MockLogbookState): MockSearchDoc[] {
  const docs: MockSearchDoc[] = []
  for (const srv of state.servers) {
    docs.push(
      buildCatalogDoc(state, 'server', srv.id, srv.id, {
        title: srv.name,
        breadcrumb: srv.name,
        server_id: srv.id,
        server_name: srv.name,
        updated_at: srv.last_scanned_at || '',
      })
    )
  }
  for (const db of state.databases) {
    const srvName = state.servers.find((s) => s.id === db.server_id)?.name || db.server_id
    docs.push(
      buildCatalogDoc(state, 'database', `${db.server_id}/${db.name}`, db.id, {
        title: db.name,
        breadcrumb: `${srvName} / ${db.name}`,
        server_id: db.server_id,
        server_name: srvName,
        database_id: db.id,
        database_name: db.name,
        updated_at: db.last_seen_at || '',
      })
    )
  }
  for (const sq of state.savedQueries) {
    const srvName = state.servers.find((s) => s.id === sq.server_id)?.name || sq.server_id
    const title = sq.title || sq.id
    docs.push({
      hit: makeMockHit({
        kind: 'saved_query',
        canonical_key: `saved_query|${sq.id}`,
        title,
        breadcrumb: [srvName, sq.database_name, title].filter(Boolean).join(' / '),
        server_id: sq.server_id,
        server_name: srvName,
        database_id: sq.database_id,
        database_name: sq.database_name,
        saved_query_id: sq.id,
        doc_status: 'documented',
        native_description: sq.description || '',
        updated_at: sq.updated_at || sq.created_at || '',
      }),
      fields: {
        native_desc: sq.description || '',
        marker: [sq.group_name, ...(sq.tags ?? [])].filter(Boolean).join(' '),
        definition: sq.sql_text || '',
        name: title,
      },
    })
  }
  return docs
}

function matchesSearchFacets(h: LogbookSearchHit, req: LogbookSearchRequest, kindSet: Set<string>): boolean {
  if (kindSet.size > 0 && !kindSet.has(h.kind.toLowerCase())) return false
  const ds = (req.doc_status ?? '').trim().toLowerCase()
  if (ds === 'documented' && h.doc_status !== 'documented') return false
  if (ds === 'human_only' && !h.has_human_note) return false
  if (ds === 'ai_draft' && (!h.has_ai_draft || h.has_human_note)) return false
  if (ds === 'undocumented' && (h.doc_status !== 'undocumented' || h.kind === 'saved_query')) return false
  const mk = (req.marker ?? '').trim().toLowerCase()
  if (mk === 'any' && !h.marker) return false
  if (mk && mk !== 'all' && mk !== 'any' && h.marker !== mk) return false
  if (req.has_dependencies && h.outgoing_dep_count + h.incoming_dep_count === 0) return false
  if (req.schema_name && h.schema_name.toLowerCase() !== req.schema_name.trim().toLowerCase()) return false
  if (req.data_type && !h.data_type.toLowerCase().includes(req.data_type.trim().toLowerCase())) return false
  return true
}

export function searchMockLogbook(state: MockLogbookState, req: LogbookSearchRequest): LogbookSearchResult {
  const rawQuery = (req.query ?? '').trim()
  const { terms, hasQuoted } = parseMockSearchTerms(rawQuery)
  const allowedFields = (req.match_in ?? []).map((f) => f.trim().toLowerCase()).filter(Boolean)
  const kindSet = new Set((req.kinds ?? []).map((k) => k.trim().toLowerCase()).filter(Boolean))
  const scope = buildMockDocs(state).filter(
    ({ hit }) =>
      (!req.server_id || hit.server_id === req.server_id) &&
      (!req.database_id || hit.database_id === req.database_id)
  )

  const evalQuery = (mode: 'AND' | 'OR'): LogbookSearchHit[] =>
    scope
      .map(({ hit, fields }) => {
        if (terms.length === 0) return { ...hit }
        const entries = Object.entries(fields).filter(
          ([k, v]) => v && (allowedFields.length === 0 || allowedFields.includes(k))
        )
        const matchedFields = entries.filter(([, v]) => terms.some((t) => foldMockText(v).includes(t))).map(([k]) => k)
        const combined = foldMockText(entries.map(([, v]) => v).join(' '))
        const ok = mode === 'AND' ? terms.every((t) => combined.includes(t)) : terms.some((t) => combined.includes(t))
        const snippetField = matchedFields[0] ?? ''
        if (!ok || !snippetField) return null
        return {
          ...hit,
          matched_fields: matchedFields,
          snippet_field: snippetField,
          snippet_segments: buildMockSnippet(fields[snippetField] ?? '', terms),
          score: matchedFields.length,
        }
      })
      .filter((h): h is LogbookSearchHit => h !== null)

  let matched = evalQuery('AND')
  let filtered = matched.filter((h) => matchesSearchFacets(h, req, kindSet))
  let relaxedMatch = false
  if (filtered.length === 0 && terms.length >= 2 && !hasQuoted) {
    const orMatched = evalQuery('OR')
    const orFiltered = orMatched.filter((h) => matchesSearchFacets(h, req, kindSet))
    if (orFiltered.length > 0) {
      matched = orMatched
      filtered = orFiltered
      relaxedMatch = true
    }
  }

  const facets = { by_kind: {} as Record<string, number>, by_marker: {} as Record<string, number>, documented_count: 0, undocumented_count: 0, schemas: [] as string[] }
  for (const h of matched) {
    facets.by_kind[h.kind] = (facets.by_kind[h.kind] ?? 0) + 1
    if (h.marker) facets.by_marker[h.marker] = (facets.by_marker[h.marker] ?? 0) + 1
    if (h.doc_status === 'documented') facets.documented_count += 1
    else if (h.kind !== 'saved_query') facets.undocumented_count += 1
  }

  const sortBy = req.sort_by || 'relevance'
  filtered.sort((a, b) => {
    if (sortBy === 'name_asc') return a.title.localeCompare(b.title)
    if (sortBy === 'updated_desc') return b.updated_at.localeCompare(a.updated_at)
    if (terms.length > 0) return b.score - a.score || a.title.localeCompare(b.title)
    if (a.doc_status !== b.doc_status) return a.doc_status === 'documented' ? -1 : 1
    return b.updated_at.localeCompare(a.updated_at) || a.title.localeCompare(b.title)
  })

  const limit = Math.min(200, Math.max(1, req.limit ?? 50))
  const offset = Math.max(0, req.offset ?? 0)
  return { query: rawQuery, total: filtered.length, has_more: offset + limit < filtered.length, relaxed_match: relaxedMatch, took_ms: 1, items: filtered.slice(offset, offset + limit), facets }
}

function mockDbScore(s: LogbookDatabaseSummary): number {
  return (
    (s.human_note ? 3 : 0) +
    (s.has_ai_draft ? 2 : 0) +
    (s.marker ? 2 : 0) +
    (s.db_status ? 2 : 0) +
    (s.outgoing_dep_count + s.incoming_dep_count) * 2 +
    s.saved_query_count * 2
  )
}

export function buildMockLogbookOverview(state: MockLogbookState, serverID: string, databaseID: string): LogbookOverview {
  const databases: LogbookDatabaseSummary[] = state.databases
    .map((db) => {
      const srv = state.servers.find((s) => s.id === db.server_id)
      const key = `${db.server_id}/${db.name}`
      const anns = findEntityAnnotations(state, 'database', key)
      const human = anns.find((a) => a.source !== 'ai_draft')?.notes.trim() ?? ''
      const hasDraft = anns.some((a) => a.source === 'ai_draft' && a.notes.trim())
      return {
        server_id: db.server_id,
        server_name: srv?.name || db.server_id,
        server_engine: srv?.engine || '',
        database_id: db.id,
        database_name: db.name,
        canonical_key: key,
        human_note: human,
        has_ai_draft: hasDraft,
        marker: findEntityMarker(state, 'database', db.id, key),
        db_status: findEntityDBStatus(state, 'database', db.id, key),
        object_count: 0,
        routine_count: 0,
        documented_objects: 0,
        documented_columns: 0,
        documented_routines: 0,
        saved_query_count: state.savedQueries.filter((q) => q.database_id === db.id).length,
        outgoing_dep_count: listEntityDeps(state, 'database', key, false).length,
        incoming_dep_count: listEntityDeps(state, 'database', key, true).length,
        updated_at: anns[0]?.updated_at || db.last_seen_at || '',
      }
    })
    .sort((a, b) => a.server_name.localeCompare(b.server_name) || a.database_name.localeCompare(b.database_name))

  let active = databases.find((s) => databaseID && s.database_id === databaseID) ?? null
  if (!active) {
    const candidates = databases.filter((s) => !serverID || s.server_id === serverID)
    for (const c of candidates) {
      if (!active || mockDbScore(c) > mockDbScore(active)) active = c
    }
  }

  let activeDatabase: LogbookDatabaseDetail | null = null
  if (active) {
    const anns = findEntityAnnotations(state, 'database', active.canonical_key)
    activeDatabase = {
      server_id: active.server_id,
      server_name: active.server_name,
      server_engine: active.server_engine,
      database_id: active.database_id,
      database_name: active.database_name,
      canonical_key: active.canonical_key,
      human_note: active.human_note,
      ai_drafts: anns.filter((a) => a.source === 'ai_draft'),
      marker: active.marker,
      db_status: active.db_status,
      total_objects: 0,
      total_routines: 0,
      documented_object_count: 0,
      documented_column_count: 0,
      documented_routine_count: 0,
      undocumented_object_count: 0,
      undocumented_routine_count: 0,
      documented_objects: [],
      documented_routines: [],
      database_dependencies: listEntityDeps(state, 'database', active.canonical_key, false),
      incoming_dependencies: listEntityDeps(state, 'database', active.canonical_key, true),
      saved_queries: state.savedQueries.filter((q) => q.database_id === active.database_id),
    }
  }
  return { databases, active_database: activeDatabase }
}
