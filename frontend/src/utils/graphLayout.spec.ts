import { describe, expect, it } from 'vitest'
import type { GraphPayload } from '../types/api'
import {
  applyGraphFocusStyles,
  filterGraphForView,
  formatEdgeCanvasLabel,
  isSystemPrincipalName,
  layoutGraphWithDagre,
  nodeDimensions,
} from './graphLayout'

describe('graphLayout utilities', () => {
  it('identifies system principal names accurately across Postgres and SQL Server', () => {
    expect(isSystemPrincipalName('pg_read_all_data')).toBe(true)
    expect(isSystemPrincipalName('db_datareader')).toBe(true)
    expect(isSystemPrincipalName('public')).toBe(true)
    expect(isSystemPrincipalName('NT SERVICE\\MSSQLSERVER')).toBe(true)
    expect(isSystemPrincipalName('app_billing_svc')).toBe(false)
    expect(isSystemPrincipalName('tejonmap_ro')).toBe(false)
  })

  it('hides Level 2 principals by default and allows revealing non-system or all principals', () => {
    const raw: GraphPayload = {
      level: 2,
      nodes: [
        { id: 't1', type: 'table', label: 'dbo.Orders', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 't2', type: 'table', label: 'dbo.Audit', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 'p-sys', type: 'principal', label: 'db_owner', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 'p-app', type: 'principal', label: 'svc_orders', engine: 'mssql', provenance: 'catalog', data: {} },
      ],
      edges: [
        { id: 'e-fk', source: 't1', target: 't2', label: 'FK', provenance: 'catalog', dashed: false, data: {} },
        { id: 'e-perm', source: 'p-app', target: 't1', label: 'SELECT', provenance: 'catalog', dashed: false, data: {} },
      ],
    }

    const hidden = filterGraphForView(raw, {
      level: 2,
      showPrincipals: false,
      hideSystemPrincipals: true,
      hideIsolatedNodes: false,
    })
    expect(hidden.hiddenPrincipalCount).toBe(2)
    expect(hidden.payload.nodes.map((n) => n.id)).toEqual(['t1', 't2'])
    expect(hidden.payload.edges.map((e) => e.id)).toEqual(['e-fk'])

    const onlyApp = filterGraphForView(raw, {
      level: 2,
      showPrincipals: true,
      hideSystemPrincipals: true,
      hideIsolatedNodes: false,
    })
    expect(onlyApp.hiddenPrincipalCount).toBe(1)
    expect(onlyApp.payload.nodes.map((n) => n.id)).toEqual(['t1', 't2', 'p-app'])
  })

  it('collapses parallel edges, arranges isolated nodes below connected nodes, and dims unrelated nodes on focus', () => {
    const raw: GraphPayload = {
      level: 2,
      nodes: [
        { id: 'sp1', type: 'procedure', label: 'sp_bill', engine: 'postgres', provenance: 'code', data: {} },
        { id: 't1', type: 'table', label: 'invoices', engine: 'postgres', provenance: 'catalog', data: {} },
        { id: 'iso1', type: 'table', label: 'lonely_a', engine: 'postgres', provenance: 'catalog', data: {} },
        { id: 'iso2', type: 'table', label: 'lonely_b', engine: 'postgres', provenance: 'catalog', data: {} },
      ],
      edges: [
        { id: 'e1', source: 'sp1', target: 't1', label: 'SELECT', provenance: 'code', dashed: false, data: {} },
        { id: 'e2', source: 'sp1', target: 't1', label: 'UPDATE', provenance: 'code', dashed: false, data: {} },
      ],
    }

    const laidOut = layoutGraphWithDagre(raw, {
      direction: 'LR',
      selectedNodeId: 'sp1',
      collapseParallelEdges: true,
    })

    // Parallel edges collapsed into 1 with grouped_labels preserved
    expect(laidOut.edges).toHaveLength(1)
    expect(laidOut.edges[0]?.label).toContain('(+1)')
    expect(laidOut.edges[0]?.data?.edge.data?.grouped_labels).toEqual(['SELECT', 'UPDATE'])

    const spNode = laidOut.nodes.find((n) => n.id === 'sp1')!
    const isoNode = laidOut.nodes.find((n) => n.id === 'iso1')!
    expect(isoNode.position.y).toBeGreaterThan(spNode.position.y)

    // Neighborhood focus: sp1 and t1 stay full opacity; isolated nodes dim
    expect((spNode.style as Record<string, number>).opacity).toBe(1)
    expect((laidOut.nodes.find((n) => n.id === 't1')!.style as Record<string, number>).opacity).toBe(1)
    expect((isoNode.style as Record<string, number>).opacity).toBeLessThan(0.5)
  })

  it('formats crisp FK, Level 2 contains, and topology edge labels without noisy suffixes', () => {
    expect(
      formatEdgeCanvasLabel(
        {
          id: 'e-contains',
          source: 'db-1',
          target: 'obj-1',
          label: 'contains',
          provenance: 'catalog',
          dashed: false,
          data: {},
        },
        2
      )
    ).toBe('')

    expect(
      formatEdgeCanvasLabel(
        {
          id: 'e-fdw',
          source: 'srv-1',
          target: 'unmapped:1',
          label: 'postgres_fdw',
          provenance: 'catalog',
          dashed: true,
          data: {},
        },
        1
      )
    ).toBe('postgres_fdw')

    expect(
      formatEdgeCanvasLabel(
        {
          id: 'e-4part',
          source: 'srv-1',
          target: 'srv-2',
          label: '4part',
          provenance: 'code',
          dashed: true,
          data: {},
        },
        1
      )
    ).toBe('4-part')

    const level3Payload: GraphPayload = {
      level: 3,
      nodes: [
        { id: 'orders', type: 'table', label: 'dbo.Orders', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 'customers', type: 'table', label: 'dbo.Customers', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 'tenants', type: 'table', label: 'dbo.Tenants', engine: 'mssql', provenance: 'catalog', data: {} },
      ],
      edges: [
        {
          id: 'fk-1',
          source: 'orders',
          target: 'customers',
          label: 'FK__Orders__Customer__7A8B (customer_id -> id)',
          provenance: 'catalog',
          dashed: false,
          data: { constraint_name: 'FK__Orders__Customer__7A8B', src_column: 'customer_id', dst_column: 'id' },
        },
        {
          id: 'fk-2',
          source: 'orders',
          target: 'customers',
          label: 'FK__Orders__AltCust__9C10 (alt_customer_id -> id)',
          provenance: 'catalog',
          dashed: false,
          data: { constraint_name: 'FK__Orders__AltCust__9C10', src_column: 'alt_customer_id', dst_column: 'id' },
        },
        {
          id: 'fk-same',
          source: 'orders',
          target: 'tenants',
          label: 'FK__Orders__Tenants (tenant_id -> tenant_id)',
          provenance: 'catalog',
          dashed: false,
          data: { constraint_name: 'FK__Orders__Tenants', src_column: 'tenant_id', dst_column: 'tenant_id' },
        },
      ],
    }

    const laidOut = layoutGraphWithDagre(level3Payload, { direction: 'TB', collapseParallelEdges: true })
    const custEdge = laidOut.edges.find((e) => e.target === 'customers')!
    const tenantEdge = laidOut.edges.find((e) => e.target === 'tenants')!
    expect(custEdge.label).toBe('customer_id → id (+1)')
    expect(custEdge.data?.edge.data?.grouped_labels).toHaveLength(2)
    expect(tenantEdge.label).toBe('tenant_id')
  })

  it('preserves manually dragged node coordinates when applyGraphFocusStyles updates focus opacity', () => {
    const payload: GraphPayload = {
      level: 1,
      nodes: [
        { id: 'n1', type: 'server', label: 'A', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 'n2', type: 'server', label: 'B', engine: 'postgres', provenance: 'catalog', data: {} },
        { id: 'n3', type: 'server', label: 'C', engine: 'mssql', provenance: 'catalog', data: {} },
      ],
      edges: [
        { id: 'e1', source: 'n1', target: 'n2', label: 'link', provenance: 'catalog', dashed: false, data: {} },
      ],
    }

    const laidOut = layoutGraphWithDagre(payload)
    const draggedNodes = laidOut.nodes.map((n) =>
      n.id === 'n1' ? { ...n, position: { x: 999, y: 777 } } : n
    )
    const restyled = applyGraphFocusStyles(draggedNodes, laidOut.edges, 'n1')

    const n1 = restyled.nodes.find((n) => n.id === 'n1')!
    const n3 = restyled.nodes.find((n) => n.id === 'n3')!
    expect(n1.position).toEqual({ x: 999, y: 777 })
    expect((n1.style as Record<string, number>).opacity).toBe(1)
    expect((n3.style as Record<string, number>).opacity).toBeLessThan(0.5)
  })

  it('computes density-aware Level 3 card dimensions including full-mode height cap', () => {
    const bigNode = {
      id: 'big',
      type: 'table',
      label: 'dbo.WideTable',
      engine: 'mssql',
      provenance: 'catalog',
      data: {
        columns: Array.from({ length: 100 }, (_, i) => ({ id: `c${i}`, name: `col_${i}`, data_type: 'int' })),
      },
    }
    const compact = nodeDimensions(3, bigNode, 'compact')
    const standard = nodeDimensions(3, bigNode, 'standard')
    const full = nodeDimensions(3, bigNode, 'full')
    expect(compact.height).toBeLessThan(standard.height)
    expect(full.height).toBe(340)
    expect(full.width).toBe(280)
  })

  it('lays out Level 3 nodes in radial and schema modes with positive coordinates and sub-column wrapping', () => {
    const radialPayload: GraphPayload = {
      level: 3,
      nodes: [
        { id: 'hub', type: 'table', label: 'dbo.Orders', engine: 'mssql', provenance: 'catalog', data: { selected: true, schema_name: 'dbo', name: 'Orders' } },
        { id: 'in1', type: 'table', label: 'dbo.OrderItems', engine: 'mssql', provenance: 'catalog', data: { selected: false, schema_name: 'dbo', name: 'OrderItems' } },
        { id: 'out1', type: 'table', label: 'crm.Customers', engine: 'mssql', provenance: 'catalog', data: { selected: false, schema_name: 'crm', name: 'Customers' } },
        { id: 'out2', type: 'table', label: 'fin.Currencies', engine: 'mssql', provenance: 'catalog', data: { selected: false, schema_name: 'fin', name: 'Currencies' } },
      ],
      edges: [
        { id: 'e1', source: 'in1', target: 'hub', label: 'order_id', provenance: 'catalog', dashed: false, data: {} },
        { id: 'e2', source: 'hub', target: 'out1', label: 'customer_id', provenance: 'catalog', dashed: false, data: {} },
        { id: 'e3', source: 'hub', target: 'out2', label: 'currency_id', provenance: 'catalog', dashed: false, data: {} },
      ],
    }

    const radial = layoutGraphWithDagre(radialPayload, { erLayoutMode: 'radial', erCardDensity: 'compact' })
    expect(radial.nodes).toHaveLength(4)
    for (const n of radial.nodes) {
      expect(n.position.x).toBeGreaterThanOrEqual(24)
      expect(n.position.y).toBeGreaterThanOrEqual(24)
    }

    // Schema mode: 9 tables in 'dbo' (wraps into 2 sub-columns) + 1 table in 'crm'
    const schemaNodes = [
      { id: 'crm-1', type: 'table', label: 'crm.Customers', engine: 'mssql', provenance: 'catalog', data: { schema_name: 'crm', name: 'Customers' } },
      ...Array.from({ length: 9 }, (_, i) => ({
        id: `dbo-${i}`,
        type: 'table',
        label: `dbo.Table${i}`,
        engine: 'mssql',
        provenance: 'catalog',
        data: { schema_name: 'dbo', name: `Table${i}` },
      })),
    ]
    const bySchema = layoutGraphWithDagre(
      { level: 3, nodes: schemaNodes, edges: [] },
      { erLayoutMode: 'schema', erCardDensity: 'compact' }
    )
    const crmX = bySchema.nodes.find((n) => n.id === 'crm-1')!.position.x
    const dboFirstX = bySchema.nodes.find((n) => n.id === 'dbo-0')!.position.x
    const dboEighthX = bySchema.nodes.find((n) => n.id === 'dbo-7')!.position.x
    expect(crmX).toBe(24)
    expect(dboFirstX).toBeGreaterThan(crmX)
    expect(dboEighthX).toBeGreaterThan(dboFirstX)
  })
})
