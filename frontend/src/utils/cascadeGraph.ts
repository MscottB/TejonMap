import dagre from '@dagrejs/dagre'
import { MarkerType, type Edge, type Node } from '@vue-flow/core'
import type { MessageKey } from '../i18n'
import type { CascadeEdge, CascadeNode, CascadeResult } from '../types/api'
import type { LayoutDirection } from './graphLayout'

type CascadeTranslate = (key: MessageKey, params?: Record<string, string | number>) => string

export function formatCascadeTruncatedReason(
  reason: string | undefined,
  t: CascadeTranslate
): string {
  const raw = (reason ?? '').trim()
  const nodesMatch = /^max_nodes\s*\((\d+)\)/i.exec(raw)
  if (nodesMatch?.[1]) {
    return t('cascade.warn.truncatedMaxNodes', { count: Number(nodesMatch[1]) })
  }
  const depthMatch = /^max_depth\s*\((\d+)\)/i.exec(raw)
  if (depthMatch?.[1]) {
    return t('cascade.warn.truncatedMaxDepth', { depth: Number(depthMatch[1]) })
  }
  return t('cascade.warn.truncated')
}

export interface CascadeEdgeMeta {
  labelKey: MessageKey
  stroke: string
  badgeClass: string
  pillBg: string
  pillText: string
  dashed: boolean
}

export interface CascadeStepLink {
  edge: CascadeEdge
  peer: CascadeNode | null
}

export interface CascadeStepItem {
  node: CascadeNode
  links: CascadeStepLink[]
}

export interface CascadeStepGroup {
  hop: number
  direction: 'downstream' | 'upstream'
  items: CascadeStepItem[]
}

export interface CascadeStepBreakdown {
  root: CascadeNode | null
  downstream: CascadeStepGroup[]
  upstream: CascadeStepGroup[]
  cycleEdges: CascadeEdge[]
}

export interface CascadeFlowNodeData {
  node: CascadeNode
  isRoot: boolean
  sharedIncomingCount: number
}

export interface CascadeFlowEdgeData {
  edge: CascadeEdge
}

export interface CascadeLayoutOptions {
  direction?: LayoutDirection
  selectedNodeId?: string | null
  edgeLabels?: Record<string, string>
  cycleSuffix?: string
  showAllEdgeLabels?: boolean
}

const EDGE_META_MAP: Record<string, CascadeEdgeMeta> = {
  triggers: {
    labelKey: 'cascade.edge.triggers',
    stroke: '#d97706',
    badgeClass: 'border-amber-300 bg-amber-100 text-amber-900',
    pillBg: '#fef3c7',
    pillText: '#92400e',
    dashed: false,
  },
  calls: {
    labelKey: 'cascade.edge.calls',
    stroke: '#4f46e5',
    badgeClass: 'border-indigo-300 bg-indigo-100 text-indigo-900',
    pillBg: '#e0e7ff',
    pillText: '#3730a3',
    dashed: false,
  },
  writes: {
    labelKey: 'cascade.edge.writes',
    stroke: '#e11d48',
    badgeClass: 'border-rose-300 bg-rose-100 text-rose-900',
    pillBg: '#ffe4e6',
    pillText: '#9f1239',
    dashed: false,
  },
  reads: {
    labelKey: 'cascade.edge.reads',
    stroke: '#64748b',
    badgeClass: 'border-slate-300 bg-slate-100 text-slate-700',
    pillBg: '#f1f5f9',
    pillText: '#334155',
    dashed: true,
  },
}

const DEFAULT_EDGE_META: CascadeEdgeMeta = EDGE_META_MAP.reads!

export function cascadeEdgeMeta(edgeKind: string): CascadeEdgeMeta {
  return EDGE_META_MAP[edgeKind.trim().toLowerCase()] ?? DEFAULT_EDGE_META
}

export function cascadeNodeDisplayName(node: CascadeNode, includeCrossDb = false): string {
  const base = node.schema_name ? `${node.schema_name}.${node.name}` : node.name
  if (includeCrossDb && node.cross_db && node.database_name) {
    return `${node.database_name}.${base}`
  }
  return base
}

export function buildCascadeStepGroups(result: CascadeResult): CascadeStepBreakdown {
  const nodes = result.nodes ?? []
  const edges = result.edges ?? []
  const nodeById = new Map<string, CascadeNode>()
  for (const n of nodes) nodeById.set(n.id, n)

  const root = nodes.find((n) => n.direction === 'root' || n.depth === 0) ?? null

  const downstreamByHop = new Map<number, CascadeStepItem[]>()
  const upstreamByHop = new Map<number, CascadeStepItem[]>()

  for (const node of nodes) {
    if (node.direction === 'root' || node.depth === 0) continue
    const isUpstream = node.direction === 'upstream' || node.depth < 0
    const hop = Math.max(1, Math.abs(node.depth))

    const links: CascadeStepLink[] = isUpstream
      ? edges
          .filter((e) => e.source === node.id)
          .map((edge) => ({ edge, peer: nodeById.get(edge.target) ?? null }))
      : edges
          .filter((e) => e.target === node.id)
          .map((edge) => ({ edge, peer: nodeById.get(edge.source) ?? null }))

    const targetMap = isUpstream ? upstreamByHop : downstreamByHop
    const list = targetMap.get(hop) ?? []
    list.push({ node, links })
    targetMap.set(hop, list)
  }

  const toSortedGroups = (
    map: Map<number, CascadeStepItem[]>,
    direction: 'downstream' | 'upstream'
  ): CascadeStepGroup[] =>
    Array.from(map.entries())
      .sort((a, b) => a[0] - b[0])
      .map(([hop, items]) => ({
        hop,
        direction,
        items: items.sort((a, b) =>
          cascadeNodeDisplayName(a.node, true).localeCompare(cascadeNodeDisplayName(b.node, true))
        ),
      }))

  return {
    root,
    downstream: toSortedGroups(downstreamByHop, 'downstream'),
    upstream: toSortedGroups(upstreamByHop, 'upstream'),
    cycleEdges: edges.filter((e) => Boolean(e.is_cycle)),
  }
}

function cascadeNodeDimensions(node: CascadeNode): { width: number; height: number } {
  let height = 88
  if (node.trigger_event) height += 18
  if (node.has_dynamic_sql || node.is_encrypted || node.cross_db) height += 18
  if (node.activity) height += 16
  if (node.applications && node.applications.length > 0) height += 22
  return { width: 248, height }
}

export function layoutCascadeWithDagre(
  result: CascadeResult,
  options: CascadeLayoutOptions = {}
): { nodes: Node[]; edges: Edge[] } {
  const rawNodes = result.nodes ?? []
  const rawEdges = result.edges ?? []
  const direction: LayoutDirection = options.direction ?? 'LR'
  const selectedNodeId = options.selectedNodeId ?? null
  const edgeLabels = options.edgeLabels ?? {}
  const cycleSuffix = options.cycleSuffix ?? 'cycle'
  const denseGraph = rawEdges.length > 12

  const posById = new Map<string, { x: number; y: number }>()

  if (rawNodes.length > 120 || rawEdges.length > 350) {
    // Structured O(V) grid fallback prevents synchronous Dagre UI freezes on very large cascades.
    const cols = Math.min(6, Math.max(2, Math.ceil(Math.sqrt(rawNodes.length))))
    rawNodes.forEach((n, idx) => {
      const col = idx % cols
      const row = Math.floor(idx / cols)
      posById.set(n.id, { x: 24 + col * 300, y: 24 + row * 165 })
    })
  } else if (rawNodes.length > 0) {
    const g = new dagre.graphlib.Graph()
    g.setDefaultEdgeLabel(() => ({}))
    g.setGraph({
      rankdir: direction,
      nodesep: 68,
      ranksep: direction === 'LR' ? 210 : 145,
      marginx: 28,
      marginy: 28,
    })

    const nodeIdSet = new Set<string>()
    for (const n of rawNodes) {
      nodeIdSet.add(n.id)
      g.setNode(n.id, cascadeNodeDimensions(n))
    }
    for (const e of rawEdges) {
      if (nodeIdSet.has(e.source) && nodeIdSet.has(e.target) && !e.is_cycle) {
        g.setEdge(e.source, e.target)
      }
    }
    dagre.layout(g)

    for (const n of rawNodes) {
      const dims = cascadeNodeDimensions(n)
      const pos = g.node(n.id)
      posById.set(n.id, {
        x: pos ? pos.x - dims.width / 2 : 24,
        y: pos ? pos.y - dims.height / 2 : 24,
      })
    }
  }

  const incomingSourcesByNodeId = new Map<string, Set<string>>()
  for (const e of rawEdges) {
    if (!e.is_cycle && e.source && e.target) {
      let set = incomingSourcesByNodeId.get(e.target)
      if (!set) {
        set = new Set<string>()
        incomingSourcesByNodeId.set(e.target, set)
      }
      set.add(e.source)
    }
  }

  const neighborIds = new Set<string>()
  if (selectedNodeId) {
    neighborIds.add(selectedNodeId)
    for (const e of rawEdges) {
      if (e.source === selectedNodeId) neighborIds.add(e.target)
      if (e.target === selectedNodeId) neighborIds.add(e.source)
    }
  }

  const nodes: Node[] = rawNodes.map((n) => {
    const pos = posById.get(n.id) ?? { x: 24, y: 24 }
    const dimmed = Boolean(selectedNodeId && !neighborIds.has(n.id))
    return {
      id: n.id,
      type: 'cascade',
      position: pos,
      style: { opacity: dimmed ? 0.25 : 1 },
      data: {
        node: n,
        isRoot: n.direction === 'root' || n.depth === 0,
        sharedIncomingCount: incomingSourcesByNodeId.get(n.id)?.size ?? 0,
      } satisfies CascadeFlowNodeData,
    }
  })

  const edges: Edge[] = rawEdges.map((e) => {
    const meta = cascadeEdgeMeta(e.edge_kind)
    const isIncident = !selectedNodeId || e.source === selectedNodeId || e.target === selectedNodeId
    const baseLabel = edgeLabels[e.edge_kind.toLowerCase()] || e.label || e.edge_kind.toUpperCase()
    const labelText = e.is_cycle ? `${baseLabel} (${cycleSuffix})` : baseLabel
    const showLabel =
      options.showAllEdgeLabels === true ||
      !denseGraph ||
      Boolean(e.is_cycle) ||
      (Boolean(selectedNodeId) && isIncident)

    const style: Record<string, string | number> = {
      stroke: meta.stroke,
      strokeWidth: e.edge_kind === 'reads' ? 1.5 : 2.1,
      opacity: isIncident ? 1 : 0.2,
    }
    if (meta.dashed || e.is_cycle) {
      style.strokeDasharray = e.is_cycle ? '4 3' : '5 4'
    }

    return {
      id: e.id,
      source: e.source,
      target: e.target,
      type: 'default',
      animated: Boolean(e.is_cycle),
      style,
      markerEnd: MarkerType.ArrowClosed,
      label: showLabel ? labelText : undefined,
      labelStyle: {
        fontSize: 10,
        fontWeight: 700,
        fill: meta.pillText,
      },
      labelBgStyle: {
        fill: meta.pillBg,
        fillOpacity: isIncident ? 0.95 : 0.4,
        stroke: meta.stroke,
        strokeWidth: 0.75,
      },
      labelBgPadding: [6, 3],
      labelBgBorderRadius: 6,
      data: { edge: e } satisfies CascadeFlowEdgeData,
    }
  })

  return { nodes, edges }
}

export function collectCascadeBasketItems(result: CascadeResult): {
  objectIds: string[]
  routineIds: string[]
  labels: Record<string, string>
} {
  const objectSet = new Set<string>()
  const routineSet = new Set<string>()
  const labels: Record<string, string> = {}

  for (const node of result.nodes ?? []) {
    const entityId = (node.entity_id || '').trim()
    if (!entityId) continue
    if (node.kind === 'object') {
      objectSet.add(entityId)
      labels[entityId] = cascadeNodeDisplayName(node, true)
    } else if (node.kind === 'routine') {
      routineSet.add(entityId)
      labels[entityId] = cascadeNodeDisplayName(node, true)
    }
  }

  return {
    objectIds: Array.from(objectSet),
    routineIds: Array.from(routineSet),
    labels,
  }
}
