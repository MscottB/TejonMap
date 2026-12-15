import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import LineageCard from './LineageCard.vue'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { resetApiOverride, setApiOverride, type ActivityStat, type CascadeResult, type LineageRoutine, type ObjectLineage } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function stat(over: Partial<ActivityStat>): ActivityStat {
  return {
    id: 's1',
    server_id: 'srv',
    kind: 'routine',
    database_name: 'DWH',
    schema_name: 'dbo',
    name: 'usp_CargaSabana',
    enabled: true,
    run_count: 24,
    fail_count: 0,
    window_seconds: 86400,
    last_run_at: '2026-12-10 03:00',
    last_status: '',
    last_failed_at: '',
    last_error: '',
    captured_at: '2026-12-10T12:00:00Z',
    ...over,
  }
}

function routine(over: Partial<LineageRoutine>): LineageRoutine {
  return {
    routine_id: 'r1',
    database_id: 'db1',
    database_name: 'DWH',
    schema_name: 'dbo',
    name: 'usp_CargaSabana',
    routine_type: 'PROCEDURE',
    reads: [],
    writes: [],
    external: [],
    called_by: [],
    jobs: [],
    activity: null,
    ...over,
  }
}

const lineage: ObjectLineage = {
  object_id: 'obj-sabana',
  database_name: 'DWH',
  schema_name: 'dbo',
  name: 'Sabana',
  routine_stats_captured: true,
  job_stats_captured: false,
  writers: [
    routine({
      reads: ['dbo.Clientes', 'dbo.Ventas'],
      activity: stat({}),
      jobs: [
        {
          name: 'Carga nocturna',
          step_name: 'Paso 1',
          via: 'dbo.usp_Nocturno',
          activity: stat({ id: 'j1', kind: 'job', name: 'Carga nocturna', run_count: 30, fail_count: 2, window_seconds: 30 * 86400, last_status: 'failed', last_error: 'Timeout expired' }),
        },
      ],
    }),
  ],
  readers: [routine({ routine_id: 'r2', database_id: 'db2', database_name: 'Staging', name: 'usp_Exporta', writes: ['dbo.Export'] })],
}

describe('LineageCard', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('shows what builds a table, what it feeds, how often and which job', async () => {
    setApiOverride({ ...createFallbackMockApi(), getObjectLineage: vi.fn().mockResolvedValue(lineage) })
    const wrapper = mount(LineageCard, { props: { objectId: 'obj-sabana' } })
    await flushPromises()

    expect(wrapper.get('[data-testid="lineage-writers-title"]').text()).toContain('(1)')
    expect(wrapper.get('[data-testid="lineage-readers-title"]').text()).toContain('(1)')
    const items = wrapper.findAll('[data-testid="lineage-routine"]')
    expect(items).toHaveLength(2)
    expect(items[0]!.text()).toContain('dbo.Clientes')
    expect(items[0]!.get('[data-testid="lineage-frequency"]').text()).toContain('1 h')
    const job = items[0]!.get('[data-testid="lineage-job"]').text()
    expect(job).toContain('Carga nocturna')
    expect(job).toContain('dbo.usp_Nocturno')
    expect(job).toContain('Timeout expired')
    // Reader lives in another database and has no stats row: captured, so "no runs seen" rather than "unavailable".
    expect(items[1]!.text()).toContain('Staging')
    expect(items[1]!.text()).toContain('dbo.Export')

    await items[1]!.get('button').trigger('click')
    expect(wrapper.emitted('open-routine')?.[0]).toEqual(['r2', { databaseId: 'db2', databaseName: 'Staging' }])
  })

  it('renders nothing when the backend has no lineage method', () => {
    const api = createFallbackMockApi()
    delete api.getObjectLineage
    setApiOverride(api)
    const wrapper = mount(LineageCard, { props: { objectId: 'x' } })
    expect(wrapper.find('[data-testid="lineage-card"]').exists()).toBe(false)
  })

  it('shows separate triggers section, routine calls/dynamic SQL badges, and multi-hop cascade tab with AI basket export', async () => {
    const withTriggers: ObjectLineage = {
      ...lineage,
      triggers: [
        routine({
          routine_id: 'tr-1',
          name: 'tr_Sabana_Sync',
          routine_type: 'TRIGGER',
          trigger_event: 'AFTER UPDATE',
          calls: ['dbo.usp_Propagar'],
          writes: ['dbo.Historial'],
          has_dynamic_sql: true,
        }),
      ],
    }
    const cascadeRes: CascadeResult = {
      root_id: 'obj-sabana',
      root_kind: 'object',
      server_id: 'srv-1',
      server_name: 'ProdSQL',
      engine: 'mssql',
      direction: 'downstream',
      max_depth: 4,
      writes_only: true,
      nodes: [
        {
          id: 'object:obj-sabana',
          kind: 'object',
          entity_id: 'obj-sabana',
          database_id: 'db1',
          database_name: 'DWH',
          schema_name: 'dbo',
          name: 'Sabana',
          sub_type: 'table',
          depth: 0,
          direction: 'root',
          cross_db: false,
        },
        {
          id: 'routine:tr-1',
          kind: 'routine',
          entity_id: 'tr-1',
          database_id: 'db1',
          database_name: 'DWH',
          schema_name: 'dbo',
          name: 'tr_Sabana_Sync',
          sub_type: 'TRIGGER',
          depth: 1,
          direction: 'downstream',
          cross_db: false,
          trigger_event: 'AFTER UPDATE',
          has_dynamic_sql: true,
        },
        {
          id: 'object:obj-hist',
          kind: 'object',
          entity_id: 'obj-hist',
          database_id: 'db1',
          database_name: 'DWH',
          schema_name: 'dbo',
          name: 'Historial',
          sub_type: 'table',
          depth: 2,
          direction: 'downstream',
          cross_db: false,
        },
      ],
      edges: [
        { id: 'e1', source: 'object:obj-sabana', target: 'routine:tr-1', edge_kind: 'triggers', label: 'AFTER UPDATE', cross_db: false },
        { id: 'e2', source: 'routine:tr-1', target: 'object:obj-hist', edge_kind: 'writes', label: 'INSERT', cross_db: false },
      ],
      impacted_apps: [
        {
          id: 'app-dwh',
          name: 'DWH Analítico',
          kind: 'platform',
          criticality: 'high',
          match_scope: 'direct',
          matched_nodes: ['DWH.dbo.Sabana'],
        },
      ],
      summary: {
        total_nodes: 3,
        total_edges: 2,
        max_depth_reached: 2,
        tables_affected: 2,
        triggers_hit: 1,
        routines_hit: 0,
        cross_db_hops: 0,
        cycles_detected: 0,
        dynamic_sql_count: 1,
        encrypted_count: 0,
        truncated: false,
      },
    }
    const getExecutionCascade = vi.fn().mockResolvedValue(cascadeRes)
    setApiOverride({
      ...createFallbackMockApi(),
      getObjectLineage: vi.fn().mockResolvedValue(withTriggers),
      getExecutionCascade,
    })

    const basket = useContextBasketStore()
    const wrapper = mount(LineageCard, {
      props: { objectId: 'obj-sabana', rootLabel: 'dbo.Sabana', databaseId: 'db1', databaseName: 'DWH' },
    })
    await flushPromises()

    expect(wrapper.get('[data-testid="lineage-triggers-title"]').text()).toContain('(1)')
    expect(wrapper.find('[data-testid="lineage-dynamic-sql-badge"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('dbo.usp_Propagar')

    // Switch to multi-hop cascade tab
    await wrapper.get('[data-testid="lineage-tab-cascade"]').trigger('click')
    await flushPromises()
    expect(getExecutionCascade).toHaveBeenCalledWith(
      expect.objectContaining({ root_kind: 'object', root_id: 'obj-sabana', writes_only: true })
    )
    expect(wrapper.get('[data-testid="cascade-hop-downstream-1"]').text()).toContain('DISPARA')
    expect(wrapper.get('[data-testid="cascade-hop-downstream-2"]').text()).toContain('ESCRIBE')
    expect(wrapper.find('[data-testid="cascade-warnings"]').text()).toContain('SQL dinámico')

    // Toggle writesOnly off -> re-queries with writes_only: false
    await wrapper.get('[data-testid="cascade-writes-only"]').setValue(false)
    await flushPromises()
    expect(getExecutionCascade).toHaveBeenLastCalledWith(
      expect.objectContaining({ writes_only: false })
    )

    // Click object node in hop 2 -> emits open-object
    await wrapper.get('[data-testid="cascade-step-node-object:obj-hist"] button').trigger('click')
    expect(wrapper.emitted('open-object')?.[0]).toEqual(['obj-hist'])

    // Open graph in Map -> emits open-cascade-map
    await wrapper.get('[data-testid="cascade-open-map-btn"]').trigger('click')
    expect(wrapper.emitted('open-cascade-map')?.[0]?.[0]).toEqual(
      expect.objectContaining({ rootKind: 'object', rootId: 'obj-sabana', writesOnly: false })
    )

    // Send whole chain to AI Context Basket
    await wrapper.get('[data-testid="cascade-send-basket-btn"]').trigger('click')
    expect(basket.objectIds).toEqual(['obj-sabana', 'obj-hist'])
    expect(basket.routineIds).toEqual(['tr-1'])
    expect(wrapper.find('[data-testid="cascade-basket-notice"]').exists()).toBe(true)

    // Impacted applications banner navigates directly to Applications module
    const appStore = useAppStore()
    expect(wrapper.get('[data-testid="cascade-impacted-apps"]').text()).toContain('DWH Analítico')
    await wrapper.get('[data-testid="cascade-impacted-app-app-dwh"]').trigger('click')
    expect(appStore.activeTab).toBe('applications')
    expect(appStore.pendingApplicationId).toBe('app-dwh')
  })
})
