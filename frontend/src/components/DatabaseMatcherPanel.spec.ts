import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setLocale } from '../i18n'
import { resetApiOverride, setApiOverride } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'
import { useDiscardedDbs } from '../utils/discardedDbs'
import DatabaseMatcherPanel from './DatabaseMatcherPanel.vue'

describe('DatabaseMatcherPanel', () => {
  beforeEach(() => {
    setLocale('es')
    window.localStorage.clear()
    useDiscardedDbs().clearAllDiscarded()
    resetApiOverride()
  })

  it('ranks candidate databases, displays exact column types, and persists cross-off state', async () => {
    const mock = createFallbackMockApi()
    mock.matchDatabasesByIdentifiers = vi.fn().mockResolvedValue({
      terms: ['Pedidos', 'Pedidos.estado', 'sp_Cerrar'],
      candidates: [
        {
          server_id: 'srv-1',
          server_name: 'SQL-PROD',
          engine: 'mssql',
          database_id: 'db-1',
          database_name: 'ERP_PROD',
          matched_terms_count: 3,
          total_terms_count: 3,
          exact_match_count: 3,
          score: 295,
          coverage_pct: 100,
          missing_terms: [],
          usage: {
            id: 'usg-1',
            server_id: 'srv-1',
            scope: 'database',
            database_name: 'ERP_PROD',
            schema_name: '',
            object_name: '',
            last_read_at: '2026-12-12 10:00:00',
            last_write_at: '2026-12-12 12:00:00',
            read_ops: 50,
            write_ops: 20,
            ddl_modified_at: '2026-11-01 09:00:00',
            created_at: '2022-01-01 00:00:00',
            stats_since: '2026-10-01 00:00:00',
            captured_at: '2026-12-12T12:05:00Z',
          },
          matches: [
            {
              term: 'Pedidos.estado',
              kind: 'column',
              match_type: 'exact',
              object_id: 'obj-1',
              schema_name: 'dbo',
              object_name: 'Pedidos',
              column_name: 'estado',
              data_type: 'varchar(20)',
              is_nullable: false,
              is_pk: false,
              default_expr: "'PENDIENTE'",
              check_or_enum_values: "estado IN ('PENDIENTE','CERRADO')",
            },
          ],
        },
      ],
    })
    setApiOverride(mock)

    const wrapper = mount(DatabaseMatcherPanel, {
      props: { servers: [] },
    })

    await wrapper.find('[data-testid="db-matcher-input"]').setValue('Pedidos, Pedidos.estado, sp_Cerrar')
    await wrapper.find('[data-testid="db-matcher-run-btn"]').trigger('click')
    await wrapper.vm.$nextTick()

    expect(wrapper.text()).toContain('SQL-PROD / ERP_PROD')
    expect(wrapper.text()).toContain('3/3 (100%)')
    expect(wrapper.text()).toContain('varchar(20)')
    expect(wrapper.text()).toContain('2026-12-12 12:00:00')

    // Cross off the DB and hide crossed-off candidates
    await wrapper.find('[data-testid="db-matcher-discard-db-1"]').setValue(true)
    expect(useDiscardedDbs().isDiscarded('srv-1', 'ERP_PROD')).toBe(true)

    await wrapper.find('[data-testid="db-matcher-hide-discarded"]').setValue(true)
    expect(wrapper.find('[data-testid="db-matcher-candidate-db-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="db-matcher-empty"]').exists()).toBe(true)

    wrapper.unmount()
  })
})
