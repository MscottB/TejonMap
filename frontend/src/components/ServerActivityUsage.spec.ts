import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setLocale } from '../i18n'
import { resetApiOverride, setApiOverride } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'
import { formatLocalDateTime } from '../utils/dateFormat'
import { useDiscardedDbs } from '../utils/discardedDbs'
import ServerActivityCard from './ServerActivityCard.vue'

describe('ServerActivityCard usage tabs', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setLocale('es')
    window.localStorage.clear()
    useDiscardedDbs().clearAllDiscarded()
    resetApiOverride()
  })

  it('displays DB and Table DML/DDL usage, filters unused DBs, and syncs cross-off state', async () => {
    const mock = createFallbackMockApi()
    mock.listServers = vi.fn().mockResolvedValue([
      {
        id: 'srv-1',
        name: 'SQL-PROD',
        engine: 'mssql',
        host: '10.0.0.1',
        port: 1433,
        username: 'tejonmap_ro',
        default_db: 'master',
        tls_mode: 'require',
        trust_server_cert: true,
        last_audit_status: 'green',
        last_audit_json: '',
        ro_override_allowed: false,
        engine_version: '15.0',
        engine_major_version: 15,
        engine_edition: 'Standard',
        created_at: '',
        updated_at: '',
      },
    ])
    mock.getServerActivity = vi.fn().mockResolvedValue({
      stats: [],
      routine_captured_at: '2026-12-12T12:00:00Z',
      job_captured_at: '2026-12-12T12:00:00Z',
      routine_notes: [],
      job_notes: [],
      usage_captured_at: '2026-12-12T12:00:00Z',
      server_started_at: '2026-10-01 08:00:00',
      usage_notes: [],
      database_usage: [
        {
          id: 'u-db-1',
          server_id: 'srv-1',
          scope: 'database',
          database_name: 'ERP_PROD',
          schema_name: '',
          object_name: '',
          last_read_at: '2026-12-12 11:00:00',
          last_write_at: '2026-12-12 11:30:00',
          read_ops: 250,
          write_ops: 40,
          ddl_modified_at: '2026-11-15 09:00:00',
          created_at: '2021-01-01 00:00:00',
          stats_since: '2026-10-01 08:00:00',
          captured_at: '2026-12-12T12:00:00Z',
        },
        {
          id: 'u-db-2',
          server_id: 'srv-1',
          scope: 'database',
          database_name: 'OLD_BACKUP',
          schema_name: '',
          object_name: '',
          last_read_at: '',
          last_write_at: '',
          read_ops: 0,
          write_ops: 0,
          ddl_modified_at: '2020-05-01 00:00:00',
          created_at: '2020-05-01 00:00:00',
          stats_since: '2026-10-01 08:00:00',
          captured_at: '2026-12-12T12:00:00Z',
        },
      ],
      table_usage: [
        {
          id: 'u-tbl-1',
          server_id: 'srv-1',
          scope: 'table',
          database_name: 'ERP_PROD',
          schema_name: 'dbo',
          object_name: 'Pedidos',
          last_read_at: '2026-12-12 11:00:00',
          last_write_at: '2026-12-12 11:30:00',
          read_ops: 250,
          write_ops: 40,
          ddl_modified_at: '2026-11-15 09:00:00',
          created_at: '2021-01-01 00:00:00',
          stats_since: '2026-10-01 08:00:00',
          captured_at: '2026-12-12T12:00:00Z',
        },
      ],
    })
    setApiOverride(mock)

    const wrapper = mount(ServerActivityCard)
    await wrapper.find('[data-testid="server-activity-toggle"]').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    await wrapper.vm.$nextTick()

    await wrapper.find('[data-testid="server-activity-tab-database"]').trigger('click')
    expect(wrapper.find('[data-testid="server-activity-started-at"]').text()).toContain(
      formatLocalDateTime('2026-10-01 08:00:00', 'es')
    )
    expect(wrapper.findAll('[data-testid="server-activity-usage-row"]')).toHaveLength(2)

    await wrapper.find('[data-testid="server-activity-only-unused"]').setValue(true)
    const unusedRows = wrapper.findAll('[data-testid="server-activity-usage-row"]')
    expect(unusedRows).toHaveLength(1)
    expect(unusedRows[0]?.text()).toContain('OLD_BACKUP')

    await wrapper.find('[data-testid="activity-discard-db-OLD_BACKUP"]').setValue(true)
    expect(useDiscardedDbs().isDiscarded('srv-1', 'OLD_BACKUP')).toBe(true)

    await wrapper.find('[data-testid="server-activity-only-unused"]').setValue(false)
    await wrapper.find('[data-testid="server-activity-tab-table"]').trigger('click')
    expect(wrapper.text()).toContain('ERP_PROD.dbo.Pedidos')

    wrapper.unmount()
  })
})
