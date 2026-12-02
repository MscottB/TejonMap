import dagre from '@dagrejs/dagre'
import type { Edge, Node } from '@vue-flow/core'
import type { GraphEdge, GraphNode, GraphPayload } from '../types/api'

export interface FlowNodeData {
  node: GraphNode
}

export interface FlowEdgeData {
  edge: GraphEdge
}

export function nodeDimensions(level: number, node: GraphNode): { width: number; height: number } {
  if (level === 3) {
    const cols = Array.isArray(node.data?.columns) ? node.data.columns.length : 0
    return { width: 250, height: Math.min(340, 110 + cols * 22) }
  }
  if (node.type === 'server') return { width: 230, height: 96 }
  if (node.type === 'unmapped') return { width: 220, height: 84 }
  return { width: 205, height: 74 }
}

export function layoutGraphWithDagre(
  graphPayload: GraphPayload
): { nodes: Node[]; edges: Edge[] } {
  const g = new dagre.graphlib.Graph()
  g.setGraph({
    rankdir: graphPayload.level === 3 ? 'TB' : 'LR',
    nodesep: 42,
    ranksep: 85,
  })
  g.setDefaultEdgeLabel(() => ({}))

  for (const n of graphPayload.nodes) {
    const dim = nodeDimensions(graphPayload.level, n)
    g.setNode(n.id, { width: dim.width, height: dim.height })
  }
  for (const e of graphPayload.edges) {
    if (g.hasNode(e.source) && g.hasNode(e.target)) {
      g.setEdge(e.source, e.target)
    }
  }

  dagre.layout(g)

  const nodes: Node[] = graphPayload.nodes.map((n) => {
    const pos = g.node(n.id)
    const dim = nodeDimensions(graphPayload.level, n)
    return {
      id: n.id,
      type: 'tejon',
      position: pos
        ? { x: Math.round(pos.x - dim.width / 2), y: Math.round(pos.y - dim.height / 2) }
        : { x: 0, y: 0 },
      data: { node: n } satisfies FlowNodeData,
    }
  })

  const edges: Edge[] = graphPayload.edges.map((e) => ({
    id: e.id,
    source: e.source,
    target: e.target,
    label: e.label ? `${e.label} · ${e.provenance}` : e.provenance,
    animated: e.provenance === 'session',
    style: e.dashed
      ? { strokeDasharray: '6 4', stroke: e.provenance === 'code' ? '#4f46e5' : '#d97706', strokeWidth: 2 }
      : { stroke: e.provenance === 'manual' ? '#0FA968' : '#334155', strokeWidth: 2 },
    data: { edge: e } satisfies FlowEdgeData,
  }))

  return { nodes, edges }
}

export function provenanceBadgeClass(prov: string): string {
  switch (prov) {
    case 'manual':
      return 'bg-emerald-100 text-emerald-800 border-emerald-200'
    case 'code':
      return 'bg-indigo-100 text-indigo-800 border-indigo-200'
    case 'session':
      return 'bg-sky-100 text-sky-800 border-sky-200'
    default:
      return 'bg-slate-100 text-slate-700 border-slate-200'
  }
}
