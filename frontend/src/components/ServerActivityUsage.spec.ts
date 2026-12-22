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

  it('shows confidence-graded verdicts, restart caveat, inbound refs, and delta timestamp', async () => {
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
      routine_captured_at: '2026-12-22T12:00:00Z',
      job_captured_at: '2026-12-22T12:00:00Z',
      routine_notes: [],
      job_notes: [],
      usage_captured_at: '2026-12-22T12:00:00Z',
      server_started_at: '2026-12-20 08:00:00',
      usage_notes: [],
      database_usage: [
        {
          id: 'u-db-delta',
          server_id: 'srv-1',
          scope: 'database',
          database_name: 'PG_DELTA',
          schema_name: '',
          object_name: '',
          last_read_at: '',
          last_write_at: '',
          last_observed_activity_at: '2026-12-21T10:00:00Z',
          read_ops: 20,
          write_ops: 5,
          ddl_modified_at: '',
          created_at: '',
          stats_since: '2026-12-20 08:00:00',
          captured_at: '2026-12-22T12:00:00Z',
        },
        {
          id: 'u-db-quiet',
          server_id: 'srv-1',
          scope: 'database',
          database_name: 'OLD_RESTART',
          schema_name: '',
          object_name: '',
          last_read_at: '',
          last_write_at: '2026-08-01 00:00:00',
          last_observed_activity_at: '2026-08-01 00:00:00',
          read_ops: 0,
          write_ops: 0,
          ddl_modified_at: '',
          created_at: '',
          stats_since: '2026-12-20 08:00:00',
          captured_at: '2026-12-22T12:00:00Z',
        },
      ],
      table_usage: [],
      database_activity: {
        pg_delta: {
          verdict: 'active',
          activity_source: 'delta',
          last_activity_at: '2026-12-21T10:00:00Z',
          days_since_activity: 1,
          observation_days: 2,
          read_ops: 20,
          write_ops: 5,
          active_sessions: 0,
          inbound_refs: 0,
        },
        old_restart: {
          verdict: 'quiet',
          activity_source: 'native',
          last_activity_at: '2026-08-01 00:00:00',
          days_since_activity: 143,
          observation_days: 2,
          restarted_after_last_use: true,
          read_ops: 0,
          write_ops: 0,
          active_sessions: 0,
          inbound_refs: 2,
        },
      },
    })
    setApiOverride(mock)

    const wrapper = mount(ServerActivityCard)
    await wrapper.find('[data-testid="server-activity-toggle"]').trigger('click')
    await new Promise((r) => setTimeout(r, 0))
    await wrapper.vm.$nextTick()
    await wrapper.find('[data-testid="server-activity-tab-database"]').trigger('click')

    expect(wrapper.find('[data-testid="server-activity-delta-ts"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="server-activity-inbound-refs"]').text()).toContain('2')
    expect(wrapper.find('[data-testid="server-activity-restart-flag"]').exists()).toBe(true)

    await wrapper.find('[data-testid="server-activity-only-unused"]').setValue(true)
    const rows = wrapper.findAll('[data-testid="server-activity-usage-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0]?.text()).toContain('OLD_RESTART')

    wrapper.unmount()
  })
})
