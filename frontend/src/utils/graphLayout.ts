import dagre from '@dagrejs/dagre'
import { MarkerType, type Edge, type Node } from '@vue-flow/core'
import type { GraphEdge, GraphNode, GraphPayload } from '../types/api'
import { splitNodeSchemaName, type ErCardDensity, type ErLayoutMode } from './erViews'

export type LayoutDirection = 'LR' | 'TB'

export interface LayoutOptions {
  direction?: LayoutDirection
  selectedNodeId?: string | null
  collapseParallelEdges?: boolean
  erLayoutMode?: ErLayoutMode
  erCardDensity?: ErCardDensity
}

export interface MapViewFilterOptions {
  level: 1 | 2 | 3
  showPrincipals: boolean
  hideSystemPrincipals: boolean
  hideIsolatedNodes: boolean
}

export interface FilteredGraphResult {
  payload: GraphPayload
  hiddenPrincipalCount: number
  hiddenIsolatedCount: number
  availableIsolatedCount: number
}

export interface FlowNodeData {
  node: GraphNode
}

export interface FlowEdgeData {
  edge: GraphEdge
}

const SYSTEM_PRINCIPAL_EXACT = new Set([
  'public',
  'guest',
  'sys',
  'information_schema',
  'dbo',
  'sa',
])

export function isSystemPrincipalName(name: string): boolean {
  const lower = (name || '').trim().toLowerCase()
  if (!lower) return false
  if (SYSTEM_PRINCIPAL_EXACT.has(lower)) return true
  return (
    lower.startsWith('pg_') ||
    lower.startsWith('db_') ||
    lower.startsWith('##') ||
    lower.startsWith('nt service\\') ||
    lower.startsWith('nt authority\\')
  )
}

export function filterGraphForView(
  raw: GraphPayload,
  opts: MapViewFilterOptions
): FilteredGraphResult {
  let hiddenPrincipalCount = 0
  let nodes = raw.nodes

  if (raw.level === 2) {
    nodes = raw.nodes.filter((n) => {
      if ((n.type || '').toLowerCase() !== 'principal') return true
      if (!opts.showPrincipals) {
        hiddenPrincipalCount += 1
        return false
      }
      if (opts.hideSystemPrincipals && isSystemPrincipalName(n.label)) {
        hiddenPrincipalCount += 1
        return false
      }
      return true
    })
  }

  const keepSet = new Set(nodes.map((n) => n.id))
  let edges = raw.edges.filter((e) => keepSet.has(e.source) && keepSet.has(e.target))

  let hiddenIsolatedCount = 0
  let availableIsolatedCount = 0
  if (edges.length > 0) {
    const connected = new Set<string>()
    for (const e of edges) {
      connected.add(e.source)
      connected.add(e.target)
    }
    const connectedNodes = nodes.filter((n) => connected.has(n.id))
    if (connectedNodes.length > 0) {
      availableIsolatedCount = nodes.length - connectedNodes.length
      if (opts.hideIsolatedNodes) {
        hiddenIsolatedCount = availableIsolatedCount
        nodes = connectedNodes
        const nextKeep = new Set(nodes.map((n) => n.id))
        edges = edges.filter((e) => nextKeep.has(e.source) && nextKeep.has(e.target))
      }
    }
  }

  return {
    payload: {
      level: raw.level,
      nodes,
      edges,
      available_unmapped_count: raw.available_unmapped_count,
      available_session_bridge_count: raw.available_session_bridge_count,
    },
    hiddenPrincipalCount,
    hiddenIsolatedCount,
    availableIsolatedCount,
  }
}

export function nodeDimensions(
  level: number,
  node: GraphNode,
  erCardDensity: ErCardDensity = 'standard'
): { width: number; height: number } {
  if (level === 3) {
    const cols = Array.isArray(node.data?.columns) ? node.data.columns.length : 0
    const partitions = typeof node.data?.partition_count === 'number' ? node.data.partition_count : 0
    if (erCardDensity === 'compact') {
      return {
        width: 228,
        height: 88 + (partitions > 0 ? 22 : 0),
      }
    }
    if (erCardDensity === 'full') {
      return {
        width: 280,
        height: Math.min(340, Math.max(120, 78 + cols * 20 + (partitions > 0 ? 24 : 0))),
      }
    }
    return {
      width: 256,
      height: Math.max(112, 74 + Math.min(cols, 6) * 20 + (cols > 6 ? 18 : 0) + (partitions > 0 ? 24 : 0)),
    }
  }
  if (node.type === 'server') {
    return { width: 256, height: 126 }
  }
  return { width: 232, height: 84 }
}

const EDGE_TOKEN_LABELS: Record<string, string> = {
  '4part': '4-part',
  openquery: 'OPENQUERY',
  foreign_table: 'foreign table',
}

function truncateEdgeText(text: string, maxLen: number): string {
  if (text.length <= maxLen) return text
  return `${text.slice(0, maxLen - 1)}…`
}

function humanizeEdgeToken(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed) return ''
  const collapsedMatch = trimmed.match(/^(.*?)\s*(\(\+\d+\))$/)
  const base = collapsedMatch && collapsedMatch[1] ? collapsedMatch[1].trim() : trimmed
  const suffix = collapsedMatch && collapsedMatch[2] ? ` ${collapsedMatch[2]}` : ''
  const mapped = EDGE_TOKEN_LABELS[base.toLowerCase()] ?? base
  return `${truncateEdgeText(mapped, 26)}${suffix}`
}

export function formatEdgeCanvasLabel(edge: GraphEdge, level: number): string {
  const rawLabel = (edge.label || '').trim()
  if (level === 2 && edge.provenance === 'catalog' && rawLabel.toLowerCase() === 'contains') {
    return ''
  }

  const srcCol = typeof edge.data?.src_column === 'string' ? edge.data.src_column.trim() : ''
  const dstCol = typeof edge.data?.dst_column === 'string' ? edge.data.dst_column.trim() : ''
  if (srcCol && dstCol) {
    const baseFk = srcCol.toLowerCase() === dstCol.toLowerCase() ? srcCol : `${srcCol} → ${dstCol}`
    const groupedCount = typeof edge.data?.grouped_count === 'number' ? edge.data.grouped_count : 1
    const suffix = groupedCount > 1 ? ` (+${groupedCount - 1})` : ''
    return `${truncateEdgeText(baseFk, 28)}${suffix}`
  }

  if (rawLabel) {
    return humanizeEdgeToken(rawLabel)
  }
  return edge.provenance || ''
}

function collapseEdgesByDirectionAndProvenance(edges: GraphEdge[]): GraphEdge[] {
  const groups = new Map<string, GraphEdge[]>()
  for (const e of edges) {
    const key = `${e.source}|${e.target}|${e.provenance || ''}`
    const bucket = groups.get(key)
    if (bucket) {
      bucket.push(e)
    } else {
      groups.set(key, [e])
    }
  }

  const out: GraphEdge[] = []
  for (const group of groups.values()) {
    const first = group[0]
    if (!first) continue
    if (group.length === 1) {
      out.push(first)
      continue
    }
    const labels = group
      .map((item) => item.label?.trim() || item.provenance || item.id)
      .filter((v, idx, arr) => Boolean(v) && arr.indexOf(v) === idx)
    const primaryLabel = labels[0] || first.provenance
    const summaryLabel = `${primaryLabel} (+${group.length - 1})`
    const srcCol = typeof first.data?.src_column === 'string' ? first.data.src_column : undefined
    const dstCol = typeof first.data?.dst_column === 'string' ? first.data.dst_column : undefined
    out.push({
      ...first,
      label: summaryLabel,
      dashed: group.every((item) => item.dashed),
      data: {
        ...(first.data ?? {}),
        ...(srcCol && dstCol ? { src_column: srcCol, dst_column: dstCol } : {}),
        grouped_count: group.length,
        grouped_labels: group.map((item) => item.label?.trim() || item.id),
      },
    })
  }
  return out
}

function edgePillTheme(provenance: string): { fill: string; stroke: string; text: string } {
  switch (provenance) {
    case 'code':
      return { fill: '#ecfdf5', stroke: '#6ee7b7', text: '#065f46' }
    case 'session':
      return { fill: '#f0f9ff', stroke: '#7dd3fc', text: '#075985' }
    case 'manual':
      return { fill: '#fffbeb', stroke: '#fcd34d', text: '#92400e' }
    default:
      return { fill: '#ffffff', stroke: '#cbd5e1', text: '#334155' }
  }
}

function edgeColorForProvenance(provenance: string): string {
  switch (provenance) {
    case 'code':
      return '#059669'
    case 'session':
      return '#0284c7'
    case 'manual':
      return '#d97706'
    default:
      return '#64748b'
  }
}

export function applyGraphFocusStyles(
  nodes: Node[],
  edges: Edge[],
  selectedNodeId: string | null | undefined
): { nodes: Node[]; edges: Edge[] } {
  const focusId = selectedNodeId?.trim() || ''
  const nodeIds = new Set(nodes.map((n) => n.id))
  const hasFocus = Boolean(focusId && nodeIds.has(focusId))
  const neighborIds = new Set<string>()
  const incidentEdgeIds = new Set<string>()

  if (hasFocus) {
    neighborIds.add(focusId)
    for (const e of edges) {
      if (e.source === focusId || e.target === focusId) {
        neighborIds.add(e.source)
        neighborIds.add(e.target)
        incidentEdgeIds.add(e.id)
      }
    }
  }

  const nextNodes: Node[] = nodes.map((n) => {
    const dimmed = hasFocus && !neighborIds.has(n.id)
    const prevStyle = typeof n.style === 'object' && n.style !== null ? n.style : {}
    return {
      ...n,
      style: { ...prevStyle, opacity: dimmed ? 0.22 : 1 },
    }
  })

  const nextEdges: Edge[] = edges.map((e) => {
    const dimmed = hasFocus && !incidentEdgeIds.has(e.id)
    const prevStyle = typeof e.style === 'object' && e.style !== null ? e.style : {}
    const updated: Edge = {
      ...e,
      style: { ...prevStyle, opacity: dimmed ? 0.14 : 1 },
    }
    if (e.labelStyle && typeof e.labelStyle === 'object') {
      updated.labelStyle = { ...e.labelStyle, opacity: dimmed ? 0.14 : 1 }
    }
    if (e.labelBgStyle && typeof e.labelBgStyle === 'object') {
      updated.labelBgStyle = { ...e.labelBgStyle, fillOpacity: dimmed ? 0.2 : 0.96 }
    }
    return updated
  })

  return { nodes: nextNodes, edges: nextEdges }
}

function layoutErRadial(
  nodes: GraphNode[],
  edges: GraphEdge[],
  density: ErCardDensity
): Map<string, { x: number; y: number }> {
  const posById = new Map<string, { x: number; y: number }>()
  if (nodes.length === 0) return posById

  const degree = new Map<string, number>()
  for (const e of edges) {
    degree.set(e.source, (degree.get(e.source) ?? 0) + 1)
    degree.set(e.target, (degree.get(e.target) ?? 0) + 1)
  }

  let focused = nodes.filter((n) => Boolean(n.data?.selected))
  if (focused.length === 0) {
    const top = [...nodes].sort((a, b) => (degree.get(b.id) ?? 0) - (degree.get(a.id) ?? 0) || a.label.localeCompare(b.label))[0]
    if (top) focused = [top]
  }
  const focusedSet = new Set(focused.map((n) => n.id))
  const neighbors = nodes.filter((n) => !focusedSet.has(n.id))

  let maxCardW = 228
  let maxCardH = 112
  for (const n of nodes) {
    const d = nodeDimensions(3, n, density)
    maxCardW = Math.max(maxCardW, d.width)
    maxCardH = Math.max(maxCardH, d.height)
  }

  // Place focused node(s) centered around (0, 0)
  const focusCols = Math.min(3, Math.max(1, Math.ceil(Math.sqrt(focused.length))))
  const focusRows = Math.ceil(focused.length / focusCols)
  const focusStepX = maxCardW + 44
  const focusStepY = maxCardH + 36
  const focusTotalW = (focusCols - 1) * focusStepX + maxCardW
  const focusTotalH = (focusRows - 1) * focusStepY + maxCardH

  focused.forEach((n, idx) => {
    const col = idx % focusCols
    const row = Math.floor(idx / focusCols)
    const dims = nodeDimensions(3, n, density)
    posById.set(n.id, {
      x: -focusTotalW / 2 + col * focusStepX + (maxCardW - dims.width) / 2,
      y: -focusTotalH / 2 + row * focusStepY + (maxCardH - dims.height) / 2,
    })
  })

  if (neighbors.length > 0) {
    const incomingSet = new Set<string>()
    const outgoingSet = new Set<string>()
    for (const e of edges) {
      if (!focusedSet.has(e.source) && focusedSet.has(e.target)) incomingSet.add(e.source)
      if (focusedSet.has(e.source) && !focusedSet.has(e.target)) outgoingSet.add(e.target)
    }

    const dirOrder = (n: GraphNode): number => {
      const isIn = incomingSet.has(n.id)
      const isOut = outgoingSet.has(n.id)
      if (isIn && !isOut) return 0
      if (isIn && isOut) return 1
      if (!isIn && isOut) return 2
      return 3
    }

    const sortedNeighbors = [...neighbors].sort(
      (a, b) => dirOrder(a) - dirOrder(b) || a.label.localeCompare(b.label)
    )

    const innerHalfDiag = Math.hypot(focusTotalW / 2, focusTotalH / 2)
    const cardDiag = Math.hypot(maxCardW, maxCardH)
    const maxRing1 = 14
    const rings: GraphNode[][] = []
    for (let i = 0; i < sortedNeighbors.length; i += maxRing1) {
      rings.push(sortedNeighbors.slice(i, i + maxRing1))
    }

    let prevRadius = innerHalfDiag
    rings.forEach((ring, ringIdx) => {
      const minCircumference = ring.length * (maxCardW + 44)
      const radiusFromCount = minCircumference / (2 * Math.PI)
      const minStep = ringIdx === 0 ? innerHalfDiag + cardDiag * 0.72 + 48 : prevRadius + maxCardH + 92
      const radiusX = Math.max(radiusFromCount, minStep)
      const radiusY = Math.max(radiusFromCount * 0.82, minStep * 0.88)
      prevRadius = Math.max(radiusX, radiusY)

      // Start at PI (left side) so incoming-only neighbors group on the left and outgoing on the right
      const startAngle = Math.PI
      ring.forEach((n, idx) => {
        const angle = startAngle + (2 * Math.PI * idx) / ring.length
        const dims = nodeDimensions(3, n, density)
        posById.set(n.id, {
          x: Math.cos(angle) * radiusX - dims.width / 2,
          y: Math.sin(angle) * radiusY - dims.height / 2,
        })
      })
    })
  }

  // Shift to positive canvas coordinates starting at (24, 24)
  let minX = Infinity
  let minY = Infinity
  for (const pos of posById.values()) {
    if (pos.x < minX) minX = pos.x
    if (pos.y < minY) minY = pos.y
  }
  const shiftX = Number.isFinite(minX) ? 24 - minX : 0
  const shiftY = Number.isFinite(minY) ? 24 - minY : 0
  for (const [id, pos] of posById.entries()) {
    posById.set(id, { x: Math.round(pos.x + shiftX), y: Math.round(pos.y + shiftY) })
  }

  return posById
}

function layoutErBySchema(
  nodes: GraphNode[],
  density: ErCardDensity
): Map<string, { x: number; y: number }> {
  const posById = new Map<string, { x: number; y: number }>()
  if (nodes.length === 0) return posById

  const groups = new Map<string, GraphNode[]>()
  for (const n of nodes) {
    const schema = splitNodeSchemaName(n).schema || '(default)'
    const bucket = groups.get(schema)
    if (bucket) bucket.push(n)
    else groups.set(schema, [n])
  }

  const sortedSchemas = Array.from(groups.keys()).sort((a, b) => a.localeCompare(b))
  const MAX_PER_SUBCOL = 7
  const SUBCOL_GAP = 36
  const SCHEMA_GAP = 104
  const ROW_GAP = 28

  let cursorX = 24
  for (const schema of sortedSchemas) {
    const items = [...(groups.get(schema) ?? [])].sort((a, b) => {
      const selDiff = Number(Boolean(b.data?.selected)) - Number(Boolean(a.data?.selected))
      return selDiff !== 0 ? selDiff : a.label.localeCompare(b.label)
    })

    const subColCount = Math.ceil(items.length / MAX_PER_SUBCOL)
    for (let sc = 0; sc < subColCount; sc++) {
      const slice = items.slice(sc * MAX_PER_SUBCOL, (sc + 1) * MAX_PER_SUBCOL)
      let cursorY = 24
      let colMaxW = 228
      for (const n of slice) {
        const dims = nodeDimensions(3, n, density)
        posById.set(n.id, { x: cursorX, y: cursorY })
        cursorY += dims.height + ROW_GAP
        if (dims.width > colMaxW) colMaxW = dims.width
      }
      cursorX += colMaxW + (sc < subColCount - 1 ? SUBCOL_GAP : SCHEMA_GAP)
    }
  }

  return posById
}

export function layoutGraphWithDagre(
  graphPayload: GraphPayload,
  options: LayoutOptions = {}
): { nodes: Node[]; edges: Edge[] } {
  const collapse = options.collapseParallelEdges ?? true
  const layoutEdges = collapse
    ? collapseEdgesByDirectionAndProvenance(graphPayload.edges)
    : graphPayload.edges

  const erCardDensity: ErCardDensity = options.erCardDensity ?? 'standard'
  const erLayoutMode: ErLayoutMode = options.erLayoutMode ?? 'hierarchy'
  const direction: LayoutDirection = options.direction ?? (graphPayload.level === 3 ? 'TB' : 'LR')
  const level3GridRowHeight =
    erCardDensity === 'compact' ? 120 : erCardDensity === 'full' ? 360 : 210

  let posById = new Map<string, { x: number; y: number }>()

  if (graphPayload.level === 3 && erLayoutMode === 'radial') {
    posById = layoutErRadial(graphPayload.nodes, layoutEdges, erCardDensity)
  } else if (graphPayload.level === 3 && erLayoutMode === 'schema') {
    posById = layoutErBySchema(graphPayload.nodes, erCardDensity)
  } else {
    const degreeById = new Map<string, number>()
    const nodeIds = new Set(graphPayload.nodes.map((n) => n.id))
    for (const e of layoutEdges) {
      if (nodeIds.has(e.source) && nodeIds.has(e.target)) {
        degreeById.set(e.source, (degreeById.get(e.source) ?? 0) + 1)
        degreeById.set(e.target, (degreeById.get(e.target) ?? 0) + 1)
      }
    }

    const connectedNodes: GraphNode[] = []
    const isolatedNodes: GraphNode[] = []
    for (const n of graphPayload.nodes) {
      if ((degreeById.get(n.id) ?? 0) > 0) {
        connectedNodes.push(n)
      } else {
        isolatedNodes.push(n)
      }
    }

    let maxConnectedBottom = 0

    const useFastGridLayout = connectedNodes.length > 120 || layoutEdges.length > 350

    if (connectedNodes.length > 0 && useFastGridLayout) {
      // Fast O(V) structured grid prevents synchronous Dagre UI freezes on huge database graphs.
      const hub =
        connectedNodes.find((n) => n.type === 'database' || n.type === 'server') ?? connectedNodes[0]
      const others = connectedNodes.filter((n) => n.id !== hub?.id)
      if (hub) {
        const hubDims = nodeDimensions(graphPayload.level, hub, erCardDensity)
        posById.set(hub.id, { x: 24, y: 24 })
        maxConnectedBottom = Math.max(maxConnectedBottom, 24 + hubDims.height)
      }
      const cols = Math.min(6, Math.max(2, Math.ceil(Math.sqrt(others.length))))
      const startX = hub ? 340 : 24
      const colWidth = erCardDensity === 'full' ? 308 : 284
      const rowHeight = graphPayload.level === 3 ? level3GridRowHeight : 124
      others.forEach((n, idx) => {
        const col = idx % cols
        const row = Math.floor(idx / cols)
        const dims = nodeDimensions(graphPayload.level, n, erCardDensity)
        const y = 24 + row * rowHeight
        posById.set(n.id, { x: startX + col * colWidth, y })
        maxConnectedBottom = Math.max(maxConnectedBottom, y + dims.height)
      })
    } else if (connectedNodes.length > 0) {
      const g = new dagre.graphlib.Graph()
      g.setDefaultEdgeLabel(() => ({}))
      g.setGraph({
        rankdir: direction,
        nodesep: graphPayload.level === 3 ? 76 : 64,
        ranksep:
          graphPayload.level === 3
            ? direction === 'LR'
              ? 175
              : 130
            : direction === 'LR'
              ? 155
              : 120,
        marginx: 24,
        marginy: 24,
      })

      for (const n of connectedNodes) {
        const dims = nodeDimensions(graphPayload.level, n, erCardDensity)
        g.setNode(n.id, dims)
      }
      const connectedIds = new Set(connectedNodes.map((n) => n.id))
      for (const e of layoutEdges) {
        if (connectedIds.has(e.source) && connectedIds.has(e.target)) {
          g.setEdge(e.source, e.target)
        }
      }
      dagre.layout(g)

      for (const n of connectedNodes) {
        const dims = nodeDimensions(graphPayload.level, n, erCardDensity)
        const pos = g.node(n.id)
        const x = pos ? pos.x - dims.width / 2 : 0
        const y = pos ? pos.y - dims.height / 2 : 0
        posById.set(n.id, { x, y })
        maxConnectedBottom = Math.max(maxConnectedBottom, y + dims.height)
      }
    }

    if (isolatedNodes.length > 0) {
      const startY = connectedNodes.length > 0 ? maxConnectedBottom + 72 : 24
      const cols = Math.min(4, Math.max(1, Math.ceil(Math.sqrt(isolatedNodes.length))))
      const colWidth = erCardDensity === 'full' ? 308 : 284
      const rowHeight = graphPayload.level === 3 ? level3GridRowHeight : 140
      isolatedNodes.forEach((n, idx) => {
        const col = idx % cols
        const row = Math.floor(idx / cols)
        posById.set(n.id, {
          x: 24 + col * colWidth,
          y: startY + row * rowHeight,
        })
      })
    }
  }

  const nodes: Node[] = graphPayload.nodes.map((n) => {
    const pos = posById.get(n.id) ?? { x: 24, y: 24 }
    return {
      id: n.id,
      type: 'tejon',
      position: pos,
      style: { opacity: 1 },
      data: { node: n } satisfies FlowNodeData,
    }
  })

  const edges: Edge[] = layoutEdges.map((e) => {
    const stroke = edgeColorForProvenance(e.provenance)
    const theme = edgePillTheme(e.provenance)
    const baseStyle: Record<string, string | number> = {
      stroke,
      strokeWidth: e.provenance === 'manual' ? 2.4 : 1.75,
      opacity: 1,
    }
    if (e.dashed) {
      baseStyle.strokeDasharray = '5 4'
    }
    const labelText = formatEdgeCanvasLabel(e, graphPayload.level)
    const commonEdge = {
      id: e.id,
      source: e.source,
      target: e.target,
      type: 'smoothstep',
      pathOptions: { borderRadius: 12, offset: 22 },
      animated: e.provenance === 'session',
      style: baseStyle,
      markerEnd: MarkerType.ArrowClosed,
      data: { edge: e } satisfies FlowEdgeData,
    }
    if (!labelText) {
      return {
        ...commonEdge,
        label: undefined,
      }
    }
    return {
      ...commonEdge,
      label: labelText,
      labelStyle: {
        fill: theme.text,
        fontSize: '10px',
        fontWeight: 600,
        fontFamily:
          graphPayload.level === 3
            ? 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace'
            : 'inherit',
        opacity: 1,
      },
      labelBgStyle: {
        fill: theme.fill,
        fillOpacity: 0.96,
        stroke: theme.stroke,
        strokeWidth: 0.9,
      },
      labelBgPadding: [7, 3],
      labelBgBorderRadius: 6,
    }
  })

  return applyGraphFocusStyles(nodes, edges, options.selectedNodeId)
}

export function extractServerDatabases(
  node: GraphNode
): Array<{ id: string; name: string; state: string; size_mb: number }> {
  const raw = node.data?.databases
  if (!Array.isArray(raw)) return []
  return raw
    .map((item) => {
      const r = item as Record<string, unknown>
      return {
        id: typeof r.id === 'string' ? r.id : '',
        name: typeof r.name === 'string' ? r.name : '',
        state: typeof r.state === 'string' ? r.state : '',
        size_mb: typeof r.size_mb === 'number' ? r.size_mb : 0,
      }
    })
    .filter((d) => d.id && d.name)
}

export function provenanceBadgeClass(provenance: string): string {
  switch (provenance) {
    case 'code':
      return 'bg-emerald-50 text-emerald-800 border-emerald-200'
    case 'session':
      return 'bg-sky-50 text-sky-800 border-sky-200'
    case 'manual':
      return 'bg-amber-50 text-amber-800 border-amber-200'
    default:
      return 'bg-slate-100 text-slate-700 border-slate-200'
  }
}
