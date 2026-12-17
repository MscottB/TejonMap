import { describe, expect, it } from 'vitest'
import type { CascadeNode, CascadeResult } from '../types/api'
import {
  buildCascadeStepGroups,
  cascadeEdgeMeta,
  cascadeNodeDisplayName,
  collectCascadeBasketItems,
  layoutCascadeWithDagre,
} from './cascadeGraph'

function makeCascadeResult(): CascadeResult {
  return {
    root_id: 'obj-orders',
    root_kind: 'object',
    server_id: 'srv-1',
    server_name: 'ProdSQL',
    engine: 'mssql',
    direction: 'both',
    max_depth: 4,
    writes_only: false,
    nodes: [
      {
        id: 'object:obj-orders',
        kind: 'object',
        entity_id: 'obj-orders',
        database_id: 'db-1',
        database_name: 'SalesDB',
        schema_name: 'dbo',
        name: 'Orders',
        sub_type: 'table',
        depth: 0,
        direction: 'root',
        cross_db: false,
      },
      {
        id: 'routine:tr-orders',
        kind: 'routine',
        entity_id: 'tr-orders',
        database_id: 'db-1',
        database_name: 'SalesDB',
        schema_name: 'dbo',
        name: 'tr_Orders_AfterInsert',
        sub_type: 'TRIGGER',
        depth: 1,
        direction: 'downstream',
        cross_db: false,
        trigger_event: 'AFTER INSERT, UPDATE',
      },
      {
        id: 'routine:sp-sync',
        kind: 'routine',
        entity_id: 'sp-sync',
        database_id: 'db-2',
        database_name: 'AuditDB',
        schema_name: 'dbo',
        name: 'usp_SyncAudit',
        sub_type: 'PROCEDURE',
        depth: 2,
        direction: 'downstream',
        cross_db: true,
        has_dynamic_sql: true,
      },
      {
        id: 'object:obj-audit',
        kind: 'object',
        entity_id: 'obj-audit',
        database_id: 'db-2',
        database_name: 'AuditDB',
        schema_name: 'dbo',
        name: 'OrderAudit',
        sub_type: 'table',
        depth: 3,
        direction: 'downstream',
        cross_db: true,
      },
      {
        id: 'routine:sp-create-order',
        kind: 'routine',
        entity_id: 'sp-create-order',
        database_id: 'db-1',
        database_name: 'SalesDB',
        schema_name: 'dbo',
        name: 'usp_CreateOrder',
        sub_type: 'PROCEDURE',
        depth: -1,
        direction: 'upstream',
        cross_db: false,
      },
    ],
    edges: [
      {
        id: 'e1',
        source: 'object:obj-orders',
        target: 'routine:tr-orders',
        edge_kind: 'triggers',
        label: 'AFTER INSERT',
        cross_db: false,
      },
      {
        id: 'e2',
        source: 'routine:tr-orders',
        target: 'routine:sp-sync',
        edge_kind: 'calls',
        label: 'EXEC',
        cross_db: true,
      },
      {
        id: 'e3',
        source: 'routine:sp-sync',
        target: 'object:obj-audit',
        edge_kind: 'writes',
        label: 'INSERT',
        cross_db: false,
      },
      {
        id: 'e4',
        source: 'routine:sp-sync',
        target: 'object:obj-orders',
        edge_kind: 'writes',
        label: 'UPDATE',
        cross_db: true,
        is_cycle: true,
      },
      {
        id: 'e5',
        source: 'routine:sp-create-order',
        target: 'object:obj-orders',
        edge_kind: 'writes',
        label: 'INSERT',
        cross_db: false,
      },
    ],
    summary: {
      total_nodes: 5,
      total_edges: 5,
      max_depth_reached: 3,
      tables_affected: 2,
      triggers_hit: 1,
      routines_hit: 2,
      cross_db_hops: 2,
      cycles_detected: 1,
      dynamic_sql_count: 1,
      encrypted_count: 0,
      truncated: false,
    },
  }
}

describe('cascadeGraph utilities', () => {
  it('groups downstream and upstream steps by hop and captures cycle edges', () => {
    const res = makeCascadeResult()
    const breakdown = buildCascadeStepGroups(res)

    expect(breakdown.root?.id).toBe('object:obj-orders')
    expect(breakdown.downstream.map((g) => g.hop)).toEqual([1, 2, 3])
    expect(breakdown.downstream[0]!.items[0]!.node.name).toBe('tr_Orders_AfterInsert')
    expect(breakdown.downstream[0]!.items[0]!.links[0]!.edge.edge_kind).toBe('triggers')
    expect(breakdown.downstream[2]!.items[0]!.node.name).toBe('OrderAudit')
    expect(breakdown.upstream).toHaveLength(1)
    expect(breakdown.upstream[0]!.hop).toBe(1)
    expect(breakdown.upstream[0]!.items[0]!.node.name).toBe('usp_CreateOrder')
    expect(breakdown.cycleEdges).toHaveLength(1)
    expect(breakdown.cycleEdges[0]!.id).toBe('e4')
  })

  it('lays out cascade graph with Dagre, dims non-neighbors on focus, and marks cycle edges', () => {
    const res = makeCascadeResult()
    const laid = layoutCascadeWithDagre(res, {
      direction: 'LR',
      selectedNodeId: 'routine:tr-orders',
      edgeLabels: { triggers: 'DISPARA', calls: 'LLAMA', writes: 'ESCRIBE', reads: 'LEE' },
      cycleSuffix: 'CICLO',
    })

    expect(laid.nodes).toHaveLength(5)
    expect(laid.edges).toHaveLength(5)
    const auditNode = laid.nodes.find((n) => n.id === 'object:obj-audit')
    const triggerNode = laid.nodes.find((n) => n.id === 'routine:tr-orders')
    expect((triggerNode?.style as Record<string, unknown>)?.opacity).toBe(1)
    expect((auditNode?.style as Record<string, unknown>)?.opacity).toBe(0.25)

    const cycleEdge = laid.edges.find((e) => e.id === 'e4')
    expect(cycleEdge?.animated).toBe(true)
    expect(String(cycleEdge?.label)).toContain('CICLO')
    expect((cycleEdge?.style as Record<string, unknown>)?.strokeDasharray).toBe('4 3')
  })

  it('uses grid fallback above 120 nodes without hanging', () => {
    const nodes: CascadeNode[] = Array.from({ length: 125 }, (_, i) => ({
      id: `object:t-${i}`,
      kind: 'object',
      entity_id: `t-${i}`,
      database_id: 'db-1',
      database_name: 'DB',
      schema_name: 'dbo',
      name: `Table_${i}`,
      sub_type: 'table',
      depth: i === 0 ? 0 : 1,
      direction: i === 0 ? 'root' : 'downstream',
      cross_db: false,
    }))
    const res: CascadeResult = {
      ...makeCascadeResult(),
      nodes,
      edges: [],
    }
    const laid = layoutCascadeWithDagre(res)
    expect(laid.nodes).toHaveLength(125)
    expect(laid.nodes[124]!.position.x).toBeGreaterThan(0)
  })

  it('collects unique objects and routines for ContextBasket and formats cross-DB names', () => {
    const res = makeCascadeResult()
    const collected = collectCascadeBasketItems(res)

    expect(collected.objectIds).toEqual(['obj-orders', 'obj-audit'])
    expect(collected.routineIds).toEqual(['tr-orders', 'sp-sync', 'sp-create-order'])
    expect(collected.labels['obj-audit']).toBe('AuditDB.dbo.OrderAudit')
    expect(cascadeNodeDisplayName(res.nodes[2]!, true)).toBe('AuditDB.dbo.usp_SyncAudit')
    expect(cascadeEdgeMeta('writes').stroke).toBe('#e11d48')
    expect(cascadeEdgeMeta('reads').dashed).toBe(true)
  })

  it('uses bezier edges, computes sharedIncomingCount, and hides non-cycle labels on dense graphs unless toggled', () => {
    const base = makeCascadeResult()
    base.edges.push({
      id: 'e6',
      source: 'routine:tr-orders',
      target: 'object:obj-audit',
      edge_kind: 'writes',
      label: 'INSERT',
      cross_db: true,
    })
    const laidSmall = layoutCascadeWithDagre(base, {
      edgeLabels: { triggers: 'DISPARA', calls: 'LLAMA', writes: 'ESCRIBE', reads: 'LEE' },
      cycleSuffix: 'CICLO',
    })
    expect(laidSmall.edges.every((e) => e.type === 'default')).toBe(true)
    const auditNode = laidSmall.nodes.find((n) => n.id === 'object:obj-audit')
    // e3 (from sp-sync) and e6 (from tr-orders) both target object:obj-audit -> sharedIncomingCount = 2
    expect((auditNode?.data as { sharedIncomingCount?: number })?.sharedIncomingCount).toBe(2)

    // N13: two parallel edges (reads + writes) from the SAME source must count as 1 origin, not 2
    const sameOrigin = makeCascadeResult()
    sameOrigin.edges.push({
      id: 'e3-read-dup',
      source: 'routine:sp-sync',
      target: 'object:obj-audit',
      edge_kind: 'reads',
      label: 'SELECT',
      cross_db: true,
    })
    const laidSameOrigin = layoutCascadeWithDagre(sameOrigin)
    const auditSameOrigin = laidSameOrigin.nodes.find((n) => n.id === 'object:obj-audit')
    expect((auditSameOrigin?.data as { sharedIncomingCount?: number })?.sharedIncomingCount).toBe(1)

    // Dense graph (> 12 edges): regular labels hidden by default, cycle label stays visible
    const denseNodes: CascadeNode[] = [
      {
        id: 'routine:root',
        kind: 'routine',
        entity_id: 'root',
        database_id: 'db-1',
        database_name: 'DB',
        schema_name: 'dbo',
        name: 'SP_Root',
        sub_type: 'PROCEDURE',
        depth: 0,
        direction: 'root',
        cross_db: false,
      },
      ...Array.from({ length: 14 }, (_, i) => ({
        id: `object:t-${i}`,
        kind: 'object' as const,
        entity_id: `t-${i}`,
        database_id: 'db-1',
        database_name: 'DB',
        schema_name: 'dbo',
        name: `Table_${i}`,
        sub_type: 'table',
        depth: 1,
        direction: 'downstream' as const,
        cross_db: false,
      })),
    ]
    const denseEdges = Array.from({ length: 14 }, (_, i) => ({
      id: `de-${i}`,
      source: 'routine:root',
      target: `object:t-${i}`,
      edge_kind: 'writes' as const,
      label: 'INSERT',
      cross_db: false,
      is_cycle: i === 13,
    }))
    const denseRes: CascadeResult = { ...base, nodes: denseNodes, edges: denseEdges }

    const laidDenseHidden = layoutCascadeWithDagre(denseRes, {
      edgeLabels: { writes: 'ESCRIBE' },
      cycleSuffix: 'CICLO',
      showAllEdgeLabels: false,
    })
    expect(laidDenseHidden.edges.find((e) => e.id === 'de-0')?.label).toBeUndefined()
    expect(String(laidDenseHidden.edges.find((e) => e.id === 'de-13')?.label)).toContain('CICLO')

    const laidDenseShown = layoutCascadeWithDagre(denseRes, {
      edgeLabels: { writes: 'ESCRIBE' },
      cycleSuffix: 'CICLO',
      showAllEdgeLabels: true,
    })
    expect(laidDenseShown.edges.find((e) => e.id === 'de-0')?.label).toBe('ESCRIBE')
  })
})
