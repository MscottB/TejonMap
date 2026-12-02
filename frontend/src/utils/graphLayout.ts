import dagre from '@dagrejs/dagre'
import { MarkerType, type Edge, type Node } from '@vue-flow/core'
import type { GraphEdge, GraphNode, GraphPayload } from '../types/api'

export type LayoutDirection = 'LR' | 'TB'

export interface LayoutOptions {
  direction?: LayoutDirection
  selectedNodeId?: string | null
  collapseParallelEdges?: boolean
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
  if (opts.hideIsolatedNodes && edges.length > 0) {
    const connected = new Set<string>()
    for (const e of edges) {
      connected.add(e.source)
      connected.add(e.target)
    }
    const filtered = nodes.filter((n) => connected.has(n.id))
    if (filtered.length > 0) {
      hiddenIsolatedCount = nodes.length - filtered.length
      nodes = filtered
      const nextKeep = new Set(nodes.map((n) => n.id))
      edges = edges.filter((e) => nextKeep.has(e.source) && nextKeep.has(e.target))
    }
  }

  return {
    payload: {
      level: raw.level,
      nodes,
      edges,
    },
    hiddenPrincipalCount,
    hiddenIsolatedCount,
  }
}

export function nodeDimensions(level: number, node: GraphNode): { width: number; height: number } {
  if (level === 3) {
    const cols = Array.isArray(node.data?.columns) ? node.data.columns.length : 0
    return {
      width: 245,
      height: Math.max(96, 56 + Math.min(cols, 8) * 20),
    }
  }
  if (node.type === 'server') {
    return { width: 245, height: 102 }
  }
  return { width: 220, height: 74 }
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
    if (group.length === 1) {
      out.push(group[0])
      continue
    }
    const first = group[0]
    const labels = group
      .map((item) => item.label?.trim() || item.provenance || item.id)
      .filter((v, idx, arr) => Boolean(v) && arr.indexOf(v) === idx)
    const primaryLabel = labels[0] || first.provenance
    const summaryLabel = `${primaryLabel} (+${group.length - 1})`
    out.push({
      ...first,
      label: summaryLabel,
      dashed: group.every((item) => item.dashed),
      data: {
        ...(first.data ?? {}),
        grouped_count: group.length,
        grouped_labels: group.map((item) => item.label?.trim() || item.id),
      },
    })
  }
  return out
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

export function layoutGraphWithDagre(
  graphPayload: GraphPayload,
  options: LayoutOptions = {}
): { nodes: Node[]; edges: Edge[] } {
  const collapse = options.collapseParallelEdges ?? true
  const layoutEdges = collapse
    ? collapseEdgesByDirectionAndProvenance(graphPayload.edges)
    : graphPayload.edges

  const direction: LayoutDirection = options.direction ?? (graphPayload.level === 3 ? 'TB' : 'LR')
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

  const posById = new Map<string, { x: number; y: number }>()
  let maxConnectedBottom = 0

  if (connectedNodes.length > 0) {
    const g = new dagre.graphlib.Graph()
    g.setDefaultEdgeLabel(() => ({}))
    g.setGraph({
      rankdir: direction,
      nodesep: 52,
      ranksep: 110,
      marginx: 24,
      marginy: 24,
    })

    for (const n of connectedNodes) {
      const dims = nodeDimensions(graphPayload.level, n)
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
      const dims = nodeDimensions(graphPayload.level, n)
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
    const colWidth = 270
    const rowHeight = graphPayload.level === 3 ? 190 : 120
    isolatedNodes.forEach((n, idx) => {
      const col = idx % cols
      const row = Math.floor(idx / cols)
      posById.set(n.id, {
        x: 24 + col * colWidth,
        y: startY + row * rowHeight,
      })
    })
  }

  const focusId = options.selectedNodeId?.trim() || ''
  const hasFocus = Boolean(focusId && nodeIds.has(focusId))
  const neighborIds = new Set<string>()
  const incidentEdgeIds = new Set<string>()
  if (hasFocus) {
    neighborIds.add(focusId)
    for (const e of layoutEdges) {
      if (e.source === focusId || e.target === focusId) {
        neighborIds.add(e.source)
        neighborIds.add(e.target)
        incidentEdgeIds.add(e.id)
      }
    }
  }

  const nodes: Node[] = graphPayload.nodes.map((n) => {
    const pos = posById.get(n.id) ?? { x: 24, y: 24 }
    const dimmed = hasFocus && !neighborIds.has(n.id)
    return {
      id: n.id,
      type: 'tejon',
      position: pos,
      style: dimmed ? { opacity: 0.22 } : { opacity: 1 },
      data: { node: n } satisfies FlowNodeData,
    }
  })

  const edges: Edge[] = layoutEdges.map((e) => {
    const stroke = edgeColorForProvenance(e.provenance)
    const dimmed = hasFocus && !incidentEdgeIds.has(e.id)
    const baseStyle: Record<string, string | number> = {
      stroke,
      strokeWidth: e.provenance === 'manual' ? 2.4 : 1.75,
      opacity: dimmed ? 0.14 : 1,
    }
    if (e.dashed) {
      baseStyle.strokeDasharray = '5 4'
    }
    const labelText = e.label ? `${e.label} · ${e.provenance}` : e.provenance
    return {
      id: e.id,
      source: e.source,
      target: e.target,
      type: 'smoothstep',
      label: labelText,
      labelStyle: {
        fill: '#0f172a',
        fontSize: '10px',
        fontWeight: 600,
        opacity: dimmed ? 0.14 : 1,
      },
      labelBgStyle: {
        fill: '#ffffff',
        fillOpacity: dimmed ? 0.2 : 0.92,
        stroke: '#cbd5e1',
        strokeWidth: 0.8,
      },
      labelBgPadding: [6, 3],
      labelBgBorderRadius: 6,
      animated: e.provenance === 'session',
      style: baseStyle,
      markerEnd: MarkerType.ArrowClosed,
      data: { edge: e } satisfies FlowEdgeData,
    }
  })

  return { nodes, edges }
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
