import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import LineageCard from './LineageCard.vue'
import { resetApiOverride, setApiOverride, type ActivityStat, type LineageRoutine, type ObjectLineage } from '../types/api'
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
})
