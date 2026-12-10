import { describe, expect, it } from 'vitest'
import type { DBObjectRecord, ForeignKeyRecord, GraphEdge, GraphNode } from '../types/api'
import {
  buildErImpactBuckets,
  buildErRelationRows,
  capErDiagram,
  collectFkColumnsByTable,
  computeCatalogFkCounts,
  computeErScope,
  filterErRelationRows,
  rankConnectedCatalogTables,
  splitNodeSchemaName,
} from './erViews'

function makeNode(id: string, label: string, selected = false, rowEstimate = 0): GraphNode {
  const [schema, name] = label.includes('.') ? label.split('.') : ['', label]
  return {
    id,
    type: 'table',
    label,
    engine: 'mssql',
    provenance: 'catalog',
    data: {
      object_id: id,
      schema_name: schema,
      name,
      selected,
      row_estimate: rowEstimate,
      columns: [
        { id: `${id}-pk`, object_id: id, ordinal_pos: 1, name: 'id', data_type: 'int', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' },
        { id: `${id}-c2`, object_id: id, ordinal_pos: 2, name: 'code', data_type: 'varchar(50)', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      ],
    },
  }
}

function makeEdge(
  id: string,
  source: string,
  target: string,
  srcColumn: string,
  dstColumn: string,
  constraintName: string
): GraphEdge {
  return {
    id,
    source,
    target,
    label: `${constraintName} (${srcColumn} -> ${dstColumn})`,
    provenance: 'catalog',
    dashed: false,
    data: {
      fk_id: id,
      src_column: srcColumn,
      dst_column: dstColumn,
      constraint_name: constraintName,
    },
  }
}

describe('erViews utilities', () => {
  it('splits schema and name cleanly from data or dotted label', () => {
    expect(splitNodeSchemaName(makeNode('t1', 'sales.Orders'))).toEqual({ schema: 'sales', name: 'Orders' })
    expect(
      splitNodeSchemaName({ id: 't2', type: 'table', label: 'dbo.Legacy', engine: 'mssql', provenance: 'catalog', data: {} })
    ).toEqual({ schema: 'dbo', name: 'Legacy' })
  })

  it('collects unique FK source columns per table', () => {
    const edges = [
      makeEdge('e1', 'orders', 'customers', 'customer_id', 'id', 'FK_Orders_Cust'),
      makeEdge('e2', 'orders', 'customers', 'alt_customer_id', 'id', 'FK_Orders_AltCust'),
      makeEdge('e3', 'orders', 'customers', 'customer_id', 'id', 'FK_Orders_CustDup'),
    ]
    expect(collectFkColumnsByTable(edges)).toEqual({
      orders: ['customer_id', 'alt_customer_id'],
    })
  })

  it('builds and filters relation rows preserving multi-FKs and direction', () => {
    const nodes = [
      makeNode('orders', 'dbo.Orders', true),
      makeNode('customers', 'dbo.Customers', false),
      makeNode('items', 'dbo.OrderItems', false),
      makeNode('invoices', 'dbo.Invoices', true),
    ]
    const edges = [
      makeEdge('e1', 'orders', 'customers', 'customer_id', 'id', 'FK_Orders_Customers'),
      makeEdge('e2', 'orders', 'customers', 'billing_customer_id', 'id', 'FK_Orders_BillingCust'),
      makeEdge('e3', 'items', 'orders', 'order_id', 'id', 'FK_Items_Orders'),
      makeEdge('e4', 'invoices', 'orders', 'order_id', 'id', 'FK_Invoices_Orders'),
    ]

    const rows = buildErRelationRows(nodes, edges, ['orders', 'invoices'])
    expect(rows).toHaveLength(4)
    expect(rows.find((r) => r.id === 'e1')?.direction).toBe('outgoing')
    expect(rows.find((r) => r.id === 'e2')?.direction).toBe('outgoing')
    expect(rows.find((r) => r.id === 'e3')?.direction).toBe('incoming')
    expect(rows.find((r) => r.id === 'e4')?.direction).toBe('between_focus')

    expect(filterErRelationRows(rows, 'incoming', '').map((r) => r.id)).toEqual(['e3', 'e4'])
    expect(filterErRelationRows(rows, 'outgoing', '').map((r) => r.id)).toEqual(['e1', 'e2', 'e4'])
    expect(filterErRelationRows(rows, 'all', 'billing_customer').map((r) => r.id)).toEqual(['e2'])
  })

  it('partitions nodes into incoming, focused, and outgoing impact buckets including bidirectional neighbors', () => {
    const nodes = [
      makeNode('orders', 'dbo.Orders', true, 12000),
      makeNode('customers', 'dbo.Customers', false, 500),
      makeNode('items', 'dbo.OrderItems', false, 50000),
      makeNode('mutual', 'dbo.Mutual', false, 100),
    ]
    const edges = [
      makeEdge('e1', 'orders', 'customers', 'customer_id', 'id', 'FK_1'),
      makeEdge('e2', 'items', 'orders', 'order_id', 'id', 'FK_2'),
      makeEdge('e3', 'mutual', 'orders', 'order_id', 'id', 'FK_3'),
      makeEdge('e4', 'orders', 'mutual', 'mutual_id', 'id', 'FK_4'),
    ]

    const buckets = buildErImpactBuckets(nodes, edges, ['orders'])
    expect(buckets.focused.map((i) => i.id)).toEqual(['orders'])
    expect(buckets.focused[0]?.pkColumns).toEqual(['id'])
    expect(buckets.incoming.map((i) => i.id)).toEqual(['mutual', 'items'])
    expect(buckets.outgoing.map((i) => i.id)).toEqual(['mutual', 'customers'])
    expect(buckets.other).toHaveLength(0)
  })

  it('computes root FK counts across partitions and self-FKs and ranks most connected tables', () => {
    const makeObj = (id: string, name: string, rowEstimate: number, parentId = ''): DBObjectRecord => ({
      id,
      database_id: 'db-1',
      schema_name: 'dbo',
      name,
      object_type: 'table',
      parent_object_id: parentId,
      row_estimate: rowEstimate,
      description: '',
      is_encrypted: false,
      metadata_json: '{}',
      content_hash: '',
      last_seen_at: '',
    })

    const objects = [
      makeObj('t-orders', 'Orders', 100),
      makeObj('t-orders-p1', 'Orders_2025', 50, 't-orders'),
      makeObj('t-customers', 'Customers', 5000),
      makeObj('t-logs', 'AuditLogs', 999999),
      makeObj('t-emp', 'Employees', 200),
    ]
    const fks: ForeignKeyRecord[] = [
      { id: 'fk1', database_id: 'db-1', constraint_name: 'FK1', src_object_id: 't-orders-p1', src_column: 'cid', dst_object_id: 't-customers', dst_column: 'id' },
      { id: 'fk2', database_id: 'db-1', constraint_name: 'FK2', src_object_id: 't-orders', src_column: 'eid', dst_object_id: 't-emp', dst_column: 'id' },
      { id: 'fk3', database_id: 'db-1', constraint_name: 'FK3', src_object_id: 't-emp', src_column: 'mgr_id', dst_object_id: 't-emp', dst_column: 'id' },
    ]

    const counts = computeCatalogFkCounts(objects, fks)
    expect(counts).toEqual({
      't-orders': 2,
      't-customers': 1,
      't-emp': 2,
    })

    const ranked = rankConnectedCatalogTables(objects, fks, 3)
    expect(ranked.map((o) => o.id)).toEqual(['t-emp', 't-orders', 't-customers'])
  })

  it('reports whether the view covers the whole database, a part of it, or a database without FK', () => {
    const obj = (id: string, parent = ''): DBObjectRecord => ({
      id, database_id: 'db-1', schema_name: 'dbo', name: id, object_type: 'table', parent_object_id: parent,
      row_estimate: 0, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '',
    })
    const objects = [obj('a'), obj('a-p1', 'a'), obj('b'), obj('c'), obj('lonely')]
    const fks: ForeignKeyRecord[] = [
      { id: 'fk1', database_id: 'db-1', constraint_name: 'FK1', src_object_id: 'a-p1', src_column: 'b_id', dst_object_id: 'b', dst_column: 'id' },
      { id: 'fk2', database_id: 'db-1', constraint_name: 'FK2', src_object_id: 'c', src_column: 'b_id', dst_object_id: 'b', dst_column: 'id' },
      // Points outside the catalog: cannot be drawn, so it must not count against a full view.
      { id: 'fk3', database_id: 'db-1', constraint_name: 'FK3', src_object_id: 'c', src_column: 'x', dst_object_id: 'gone', dst_column: 'id' },
    ]
    const nodes = ['a', 'b', 'c', 'lonely'].map((id) => makeNode(id, `dbo.${id}`))
    const edges = [makeEdge('fk1', 'a', 'b', 'b_id', 'id', 'FK1'), makeEdge('fk2', 'c', 'b', 'b_id', 'id', 'FK2')]

    expect(computeErScope(objects, fks, nodes, edges)).toEqual({
      totalTables: 4, totalFks: 2, shownTables: 4, shownFks: 2, tablesWithoutFk: 1, state: 'complete',
    })
    expect(computeErScope(objects, fks, nodes.slice(0, 2), edges.slice(0, 1))).toMatchObject({
      shownTables: 2, shownFks: 1, state: 'partial',
    })
    expect(computeErScope(objects, fks, [], [])).toMatchObject({ shownTables: 0, shownFks: 0, state: 'partial' })
    expect(computeErScope(objects, [], nodes, [])).toMatchObject({
      totalFks: 0, shownTables: 4, tablesWithoutFk: 4, state: 'no_fk',
    })
  })

  it('caps the diagram to focused tables first, then the most connected, and never below the cap', () => {
    const nodes = [
      makeNode('hub', 'dbo.Hub'),
      makeNode('leaf1', 'dbo.Leaf1'),
      makeNode('leaf2', 'dbo.Leaf2'),
      makeNode('lonely', 'dbo.Lonely'),
      makeNode('picked', 'dbo.Picked', true),
    ]
    const edges = [
      makeEdge('e1', 'leaf1', 'hub', 'hub_id', 'id', 'FK1'),
      makeEdge('e2', 'leaf2', 'hub', 'hub_id', 'id', 'FK2'),
      makeEdge('e3', 'leaf1', 'leaf2', 'l2', 'id', 'FK3'),
    ]

    const untouched = capErDiagram(nodes, edges, [], 5)
    expect(untouched.nodes).toBe(nodes)
    expect(untouched.edges).toBe(edges)

    const capped = capErDiagram(nodes, edges, [], 3)
    // 'picked' is focused (data.selected) so it wins over better-connected tables; then hub (2) and leaf1 (2, by label).
    expect(capped.nodes.map((n) => n.id)).toEqual(['hub', 'leaf1', 'picked'])
    expect(capped.edges.map((e) => e.id)).toEqual(['e1'])

    expect(capErDiagram(nodes, edges, ['lonely'], 2).nodes.map((n) => n.id)).toEqual(['lonely', 'picked'])
  })
})
