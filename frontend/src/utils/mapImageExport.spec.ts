import { describe, expect, it } from 'vitest'
import type { Edge, Node } from '@vue-flow/core'
import { buildDiagramSVG } from './mapImageExport'

describe('mapImageExport', () => {
  it('builds a standalone unclipped SVG with escaped XML, nodes, edges, and legend', () => {
    const nodes: Node[] = [
      {
        id: 'n1',
        type: 'tejon',
        position: { x: -120, y: -40 },
        data: {
          node: {
            id: 'n1',
            type: 'table',
            label: 'dbo.Orders & <Lines>',
            engine: 'mssql',
            provenance: 'catalog',
            data: {
              columns: [
                { id: 'c1', object_id: 'n1', ordinal_pos: 1, name: 'Id', data_type: 'bigint', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' },
              ],
            },
          },
        },
      },
      {
        id: 'n2',
        type: 'tejon',
        position: { x: 260, y: 80 },
        data: {
          node: {
            id: 'n2',
            type: 'table',
            label: 'dbo.Customers',
            engine: 'mssql',
            provenance: 'catalog',
            data: {},
          },
        },
      },
    ]
    const edges: Edge[] = [
      {
        id: 'e1',
        source: 'n1',
        target: 'n2',
        label: 'FK_Orders_Cust',
        style: { stroke: '#059669', strokeWidth: 2 },
      },
    ]

    const { svg, width, height } = buildDiagramSVG({
      title: 'ER Enfocado — CoreERP',
      subtitle: '2 tablas · 1 relación',
      nodes,
      edges,
      direction: 'LR',
      legendItems: [{ label: 'FK', color: '#059669' }],
    })

    expect(width).toBeGreaterThan(500)
    expect(height).toBeGreaterThan(250)
    expect(svg).toContain('<svg xmlns="http://www.w3.org/2000/svg"')
    expect(svg).toContain('dbo.Orders &amp; &lt;Lines&gt;')
    expect(svg).toContain('dbo.Customers')
    expect(svg).toContain('[PK] Id: bigint')
    expect(svg).toContain('FK_Orders_Cust')
    expect(svg).toContain('TejonMap')
    expect(svg).toContain('<g id="legend">')
  })
})
