import type { ColumnRecord, DBObjectRecord, ForeignKeyRecord, GraphEdge, GraphNode } from '../types/api'

export type ErViewMode = 'diagram' | 'relations' | 'impact'
export type ErLayoutMode = 'hierarchy' | 'radial' | 'schema'
export type ErCardDensity = 'compact' | 'standard' | 'full'
export type ErRelationDirection = 'all' | 'incoming' | 'outgoing'

export type ErRowDirection = 'incoming' | 'outgoing' | 'between_focus' | 'neighbor'

export interface ErRelationRow {
  id: string
  edge: GraphEdge
  sourceId: string
  sourceLabel: string
  sourceColumn: string
  targetId: string
  targetLabel: string
  targetColumn: string
  constraintName: string
  direction: ErRowDirection
}

export interface ErImpactItem {
  node: GraphNode
  id: string
  schema: string
  name: string
  label: string
  rowEstimate: number
  columnCount: number
  pkColumns: string[]
  incomingCount: number
  outgoingCount: number
  isFocused: boolean
}

export interface ErImpactBuckets {
  incoming: ErImpactItem[]
  focused: ErImpactItem[]
  outgoing: ErImpactItem[]
  other: ErImpactItem[]
}

export function splitNodeSchemaName(node: GraphNode): { schema: string; name: string } {
  const schema = typeof node.data?.schema_name === 'string' ? node.data.schema_name.trim() : ''
  const rawName = typeof node.data?.name === 'string' ? node.data.name.trim() : ''
  if (schema && rawName) {
    return { schema, name: rawName }
  }
  const dotIdx = node.label.indexOf('.')
  if (dotIdx > 0 && dotIdx < node.label.length - 1) {
    return {
      schema: node.label.slice(0, dotIdx),
      name: node.label.slice(dotIdx + 1),
    }
  }
  return { schema: '', name: rawName || node.label }
}

export function collectFkColumnsByTable(edges: GraphEdge[]): Record<string, string[]> {
  const map = new Map<string, Set<string>>()
  for (const edge of edges) {
    const srcCol = typeof edge.data?.src_column === 'string' ? edge.data.src_column.trim() : ''
    if (!srcCol || !edge.source) continue
    let cols = map.get(edge.source)
    if (!cols) {
      cols = new Set<string>()
      map.set(edge.source, cols)
    }
    cols.add(srcCol)
  }
  const result: Record<string, string[]> = {}
  for (const [tableId, cols] of map.entries()) {
    result[tableId] = Array.from(cols)
  }
  return result
}

function buildFocusedSet(nodes: GraphNode[], selectedObjectIds: string[]): Set<string> {
  const focused = new Set<string>(selectedObjectIds)
  for (const node of nodes) {
    if (node.data?.selected) {
      focused.add(node.id)
    }
  }
  return focused
}

export function buildErRelationRows(
  nodes: GraphNode[],
  edges: GraphEdge[],
  selectedObjectIds: string[]
): ErRelationRow[] {
  const labelById = new Map<string, string>(nodes.map((n) => [n.id, n.label]))
  const focusedSet = buildFocusedSet(nodes, selectedObjectIds)

  return edges.map((edge) => {
    const srcFocused = focusedSet.has(edge.source)
    const dstFocused = focusedSet.has(edge.target)
    let direction: ErRowDirection = 'neighbor'
    if (srcFocused && dstFocused) {
      direction = 'between_focus'
    } else if (!srcFocused && dstFocused) {
      direction = 'incoming'
    } else if (srcFocused && !dstFocused) {
      direction = 'outgoing'
    }

    const sourceColumn = typeof edge.data?.src_column === 'string' ? edge.data.src_column.trim() : ''
    const targetColumn = typeof edge.data?.dst_column === 'string' ? edge.data.dst_column.trim() : ''
    const constraintName =
      typeof edge.data?.constraint_name === 'string' ? edge.data.constraint_name.trim() : ''

    return {
      id: edge.id,
      edge,
      sourceId: edge.source,
      sourceLabel: labelById.get(edge.source) ?? edge.source,
      sourceColumn,
      targetId: edge.target,
      targetLabel: labelById.get(edge.target) ?? edge.target,
      targetColumn,
      constraintName,
      direction,
    }
  })
}

export function filterErRelationRows(
  rows: ErRelationRow[],
  direction: ErRelationDirection,
  query: string
): ErRelationRow[] {
  const needle = query.trim().toLowerCase()
  return rows.filter((row) => {
    if (direction === 'incoming' && row.direction !== 'incoming' && row.direction !== 'between_focus') {
      return false
    }
    if (direction === 'outgoing' && row.direction !== 'outgoing' && row.direction !== 'between_focus') {
      return false
    }
    if (!needle) return true
    return (
      row.sourceLabel.toLowerCase().includes(needle) ||
      row.targetLabel.toLowerCase().includes(needle) ||
      row.sourceColumn.toLowerCase().includes(needle) ||
      row.targetColumn.toLowerCase().includes(needle) ||
      row.constraintName.toLowerCase().includes(needle)
    )
  })
}

export function buildErImpactBuckets(
  nodes: GraphNode[],
  edges: GraphEdge[],
  selectedObjectIds: string[]
): ErImpactBuckets {
  const focusedSet = buildFocusedSet(nodes, selectedObjectIds)
  const incomingCounts = new Map<string, number>()
  const outgoingCounts = new Map<string, number>()
  const pointsToFocus = new Set<string>()
  const referencedByFocus = new Set<string>()

  for (const edge of edges) {
    outgoingCounts.set(edge.source, (outgoingCounts.get(edge.source) ?? 0) + 1)
    incomingCounts.set(edge.target, (incomingCounts.get(edge.target) ?? 0) + 1)
    if (!focusedSet.has(edge.source) && focusedSet.has(edge.target)) {
      pointsToFocus.add(edge.source)
    }
    if (focusedSet.has(edge.source) && !focusedSet.has(edge.target)) {
      referencedByFocus.add(edge.target)
    }
  }

  const focused: ErImpactItem[] = []
  const incoming: ErImpactItem[] = []
  const outgoing: ErImpactItem[] = []
  const other: ErImpactItem[] = []

  for (const node of nodes) {
    const split = splitNodeSchemaName(node)
    const cols = Array.isArray(node.data?.columns) ? (node.data.columns as ColumnRecord[]) : []
    const pkColumns = cols.filter((c) => c.is_pk).map((c) => c.name)
    const rowEstimate = typeof node.data?.row_estimate === 'number' ? node.data.row_estimate : 0
    const isFocused = focusedSet.has(node.id)
    const item: ErImpactItem = {
      node,
      id: node.id,
      schema: split.schema,
      name: split.name,
      label: node.label,
      rowEstimate,
      columnCount: cols.length,
      pkColumns,
      incomingCount: incomingCounts.get(node.id) ?? 0,
      outgoingCount: outgoingCounts.get(node.id) ?? 0,
      isFocused,
    }

    if (isFocused) {
      focused.push(item)
      continue
    }

    const isIn = pointsToFocus.has(node.id)
    const isOut = referencedByFocus.has(node.id)
    if (isIn) incoming.push(item)
    if (isOut) outgoing.push(item)
    if (!isIn && !isOut) other.push(item)
  }

  const byLabel = (a: ErImpactItem, b: ErImpactItem) => a.label.localeCompare(b.label)
  const byActivityThenLabel = (a: ErImpactItem, b: ErImpactItem) => {
    const diff = b.incomingCount + b.outgoingCount - (a.incomingCount + a.outgoingCount)
    return diff !== 0 ? diff : a.label.localeCompare(b.label)
  }

  focused.sort(byLabel)
  incoming.sort(byActivityThenLabel)
  outgoing.sort(byActivityThenLabel)
  other.sort(byLabel)

  return { incoming, focused, outgoing, other }
}

// Partitions collapse into their parent table, same as the backend ER builder.
function catalogRootResolver(objects: DBObjectRecord[]): (id: string) => string {
  const byId = new Map<string, DBObjectRecord>(objects.map((o) => [o.id, o]))
  return (id: string): string => {
    let curr = id
    const seen = new Set<string>()
    while (curr && !seen.has(curr)) {
      seen.add(curr)
      const obj = byId.get(curr)
      if (!obj || !obj.parent_object_id) return curr
      curr = obj.parent_object_id
    }
    return curr
  }
}

export function computeCatalogFkCounts(
  objects: DBObjectRecord[],
  foreignKeys: ForeignKeyRecord[]
): Record<string, number> {
  if (foreignKeys.length === 0) return {}
  const resolveRoot = catalogRootResolver(objects)

  const counts: Record<string, number> = {}
  for (const fk of foreignKeys) {
    const src = resolveRoot(fk.src_object_id)
    const dst = resolveRoot(fk.dst_object_id)
    if (src) counts[src] = (counts[src] ?? 0) + 1
    if (dst && dst !== src) counts[dst] = (counts[dst] ?? 0) + 1
  }
  return counts
}

export function rankConnectedCatalogTables(
  objects: DBObjectRecord[],
  foreignKeys: ForeignKeyRecord[],
  limit = 6
): DBObjectRecord[] {
  const roots = objects.filter((o) => !o.parent_object_id)
  if (roots.length === 0 || limit <= 0) return []
  const fkCounts = computeCatalogFkCounts(objects, foreignKeys)
  const labelOf = (o: DBObjectRecord) => (o.schema_name ? `${o.schema_name}.${o.name}` : o.name)

  return [...roots]
    .sort((a, b) => {
      const fkDiff = (fkCounts[b.id] ?? 0) - (fkCounts[a.id] ?? 0)
      if (fkDiff !== 0) return fkDiff
      const rowDiff = (b.row_estimate ?? 0) - (a.row_estimate ?? 0)
      if (rowDiff !== 0) return rowDiff
      return labelOf(a).localeCompare(labelOf(b))
    })
    .slice(0, limit)
}

// The canvas drops Dagre for a plain grid past 120 connected cards (graphLayout), so more is unreadable.
export const ER_DIAGRAM_MAX_TABLES = 120

export interface ErScope {
  totalTables: number
  totalFks: number
  shownTables: number
  shownFks: number
  tablesWithoutFk: number
  state: 'complete' | 'partial' | 'no_fk'
}

/** Compares what the ER view shows against the whole database catalog. */
export function computeErScope(
  objects: DBObjectRecord[],
  foreignKeys: ForeignKeyRecord[],
  nodes: GraphNode[],
  edges: GraphEdge[]
): ErScope {
  const rootIds = new Set(objects.filter((o) => !o.parent_object_id).map((o) => o.id))
  const resolveRoot = catalogRootResolver(objects)
  const connected = new Set<string>()
  let totalFks = 0
  for (const fk of foreignKeys) {
    const src = resolveRoot(fk.src_object_id)
    const dst = resolveRoot(fk.dst_object_id)
    if (!rootIds.has(src) || !rootIds.has(dst)) continue
    totalFks += 1
    connected.add(src)
    connected.add(dst)
  }
  const shownTables = nodes.filter((n) => rootIds.has(n.id)).length
  const shownFks = edges.filter((e) => rootIds.has(e.source) && rootIds.has(e.target)).length
  const totalTables = rootIds.size
  return {
    totalTables,
    totalFks,
    shownTables,
    shownFks,
    tablesWithoutFk: totalTables - connected.size,
    state:
      totalFks === 0
        ? 'no_fk'
        : shownTables >= totalTables && shownFks >= totalFks
          ? 'complete'
          : 'partial',
  }
}

/** Keeps at most `cap` tables for the diagram: focused ones first, then the most connected. */
export function capErDiagram(
  nodes: GraphNode[],
  edges: GraphEdge[],
  selectedObjectIds: string[],
  cap = ER_DIAGRAM_MAX_TABLES
): { nodes: GraphNode[]; edges: GraphEdge[] } {
  if (nodes.length <= cap) return { nodes, edges }
  const focused = buildFocusedSet(nodes, selectedObjectIds)
  const degree = new Map<string, number>()
  for (const e of edges) {
    degree.set(e.source, (degree.get(e.source) ?? 0) + 1)
    degree.set(e.target, (degree.get(e.target) ?? 0) + 1)
  }
  const keep = new Set(
    [...nodes]
      .sort((a, b) => {
        const focusDiff = Number(focused.has(b.id)) - Number(focused.has(a.id))
        if (focusDiff !== 0) return focusDiff
        const degreeDiff = (degree.get(b.id) ?? 0) - (degree.get(a.id) ?? 0)
        return degreeDiff !== 0 ? degreeDiff : a.label.localeCompare(b.label)
      })
      .slice(0, cap)
      .map((n) => n.id)
  )
  return {
    nodes: nodes.filter((n) => keep.has(n.id)),
    edges: edges.filter((e) => keep.has(e.source) && keep.has(e.target)),
  }
}
