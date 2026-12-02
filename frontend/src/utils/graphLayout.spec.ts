import { describe, expect, it } from 'vitest'
import type { GraphPayload } from '../types/api'
import {
  filterGraphForView,
  isSystemPrincipalName,
  layoutGraphWithDagre,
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
    expect(laidOut.edges[0].label).toContain('(+1)')
    expect(laidOut.edges[0].data?.edge.data?.grouped_labels).toEqual(['SELECT', 'UPDATE'])

    const spNode = laidOut.nodes.find((n) => n.id === 'sp1')!
    const isoNode = laidOut.nodes.find((n) => n.id === 'iso1')!
    expect(isoNode.position.y).toBeGreaterThan(spNode.position.y)

    // Neighborhood focus: sp1 and t1 stay full opacity; isolated nodes dim
    expect((spNode.style as Record<string, number>).opacity).toBe(1)
    expect((laidOut.nodes.find((n) => n.id === 't1')!.style as Record<string, number>).opacity).toBe(1)
    expect((isoNode.style as Record<string, number>).opacity).toBeLessThan(0.5)
  })
})
