import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { setLocale } from '../i18n'
import { resetApiOverride, setApiOverride, type DatabaseActivitySummary } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'
import ExplorerQuickCatalogCard from './ExplorerQuickCatalogCard.vue'
import LogbookDatabaseOverview from './LogbookDatabaseOverview.vue'
import LogbookInspectorPanel from './LogbookInspectorPanel.vue'
import LogbookTreePanel from './LogbookTreePanel.vue'

const quietAct: DatabaseActivitySummary = {
  verdict: 'quiet',
  last_activity_at: '2026-08-01 00:00:00',
  last_write_at: '2026-08-01 00:00:00',
  activity_source: 'native',
  days_since_activity: 143,
  observation_since: '2026-12-20 00:00:00',
  observation_days: 2,
  restarted_after_last_use: true,
  read_ops: 0,
  write_ops: 0,
  active_sessions: 0,
  inbound_refs: 2,
}

const activeAct: DatabaseActivitySummary = {
  verdict: 'active',
  last_activity_at: '2026-12-21 10:00:00',
  last_read_at: '2026-12-21 10:00:00',
  activity_source: 'native',
  days_since_activity: 1,
  observation_since: '2026-10-01 00:00:00',
  observation_days: 82,
  read_ops: 500,
  write_ops: 20,
  active_sessions: 0,
  inbound_refs: 0,
}

const srv = {
  id: 'srv-1',
  name: 'SQL-1',
  engine: 'mssql' as const,
  engine_version: '15.0',
  engine_major_version: 15,
  engine_edition: 'Standard',
  host: '10.0.0.1',
  port: 1433,
  instance_name: '',
  default_db: 'master',
  auth_mode: 'sql' as const,
  username: 'ro',
  tls_mode: 'true' as const,
  trust_server_cert: true,
  save_password: true,
  has_saved_password: true,
  ro_override_allowed: false,
  last_audit_status: 'green' as const,
  last_audit_json: '',
  last_scanned_at: '',
  database_count: 2,
  scanning: false,
}

describe('DB last-used activity UI across Logbook and Explorer', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setLocale('es')
    window.localStorage.clear()
    resetApiOverride()
  })

  it('sorts idle DBs first and renders badges + strip in LogbookDatabaseOverview', async () => {
    const wrapper = mount(LogbookDatabaseOverview, {
      props: {
        overview: {
          databases: [
            {
              server_id: 'srv-1',
              server_name: 'SQL-1',
              server_engine: 'mssql',
              database_id: 'db-a',
              database_name: 'ActiveDB',
              canonical_key: 'srv-1/ActiveDB',
              human_note: '',
              has_ai_draft: false,
              marker: '',
              object_count: 1,
              routine_count: 0,
              documented_objects: 0,
              documented_columns: 0,
              documented_routines: 0,
              saved_query_count: 0,
              outgoing_dep_count: 0,
              incoming_dep_count: 0,
              updated_at: '',
              activity: activeAct,
            },
            {
              server_id: 'srv-1',
              server_name: 'SQL-1',
              server_engine: 'mssql',
              database_id: 'db-q',
              database_name: 'QuietDB',
              canonical_key: 'srv-1/QuietDB',
              human_note: '',
              has_ai_draft: false,
              marker: '',
              object_count: 1,
              routine_count: 0,
              documented_objects: 0,
              documented_columns: 0,
              documented_routines: 0,
              saved_query_count: 0,
              outgoing_dep_count: 0,
              incoming_dep_count: 0,
              updated_at: '',
              activity: quietAct,
            },
          ],
          active_database: {
            server_id: 'srv-1',
            server_name: 'SQL-1',
            server_engine: 'mssql',
            database_id: 'db-q',
            database_name: 'QuietDB',
            canonical_key: 'srv-1/QuietDB',
            human_note: '',
            ai_drafts: [],
            marker: '',
            total_objects: 1,
            total_routines: 0,
            documented_object_count: 0,
            documented_column_count: 0,
            documented_routine_count: 0,
            undocumented_object_count: 1,
            undocumented_routine_count: 0,
            documented_objects: [],
            documented_routines: [],
            database_dependencies: [],
            incoming_dependencies: [],
            saved_queries: [],
            activity: quietAct,
          },
        },
      },
    })

    expect(wrapper.find('[data-testid="overview-db-activity-badge-db-q"]').text()).toContain('143')
    expect(wrapper.find('[data-testid="overview-active-db-activity-strip"]').text()).toContain('2')

    await wrapper.find('[data-testid="overview-db-sort"]').setValue('idle')
    const cards = wrapper.findAll('[data-testid^="overview-db-card-"]')
    expect(cards[0]?.attributes('data-testid')).toBe('overview-db-card-db-q')
    wrapper.unmount()
  })

  it('sorts idle DBs first and shows quiet pill in LogbookTreePanel', async () => {
    const wrapper = mount(LogbookTreePanel, {
      props: {
        servers: [srv],
        databasesByServer: {
          'srv-1': [
            { id: 'db-a', server_id: 'srv-1', name: 'ActiveDB', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 10, metadata_json: '', last_seen_at: '' },
            { id: 'db-q', server_id: 'srv-1', name: 'QuietDB', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 5, metadata_json: '', last_seen_at: '' },
          ],
        },
        catalogByDb: {},
        columnsByObj: {},
        annotations: [],
        dependencies: [],
        bookmarks: [],
        activityByDbId: { 'db-a': activeAct, 'db-q': quietAct },
        expandedServers: { 'srv-1': true },
        expandedDbs: {},
        expandedObjs: {},
        loadingDbs: {},
        loadingObjs: {},
        selectedKey: '',
        loading: false,
      },
    })

    expect(wrapper.find('[data-testid="logbook-tree-db-activity-db-q"]').text()).toContain('143')
    expect(wrapper.find('[data-testid="logbook-tree-db-activity-db-a"]').exists()).toBe(false)

    await wrapper.find('[data-testid="logbook-tree-sort"]').setValue('idle')
    const dbButtons = wrapper.findAll('[data-testid^="logbook-node-database-"]')
    expect(dbButtons[0]?.attributes('data-testid')).toBe('logbook-node-database-db-q')
    wrapper.unmount()
  })

  it('renders activity summary card in LogbookInspectorPanel for databases', async () => {
    setApiOverride(createFallbackMockApi())
    const wrapper = mount(LogbookInspectorPanel, {
      props: {
        selected: {
          kind: 'database',
          canonicalKey: 'srv-1/QuietDB',
          label: 'QuietDB',
          serverId: 'srv-1',
          serverName: 'SQL-1',
          databaseId: 'db-q',
          databaseName: 'QuietDB',
          objectId: '',
          schemaName: '',
          objectName: '',
          columnName: '',
        },
        selectedDbActivity: quietAct,
        servers: [srv],
        databasesByServer: {
          'srv-1': [
            { id: 'db-q', server_id: 'srv-1', name: 'QuietDB', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 5, metadata_json: '', last_seen_at: '' },
          ],
        },
        annotations: [],
        dependencies: [],
        bookmarks: [],
        descDraft: '',
        savingDesc: false,
        savingDep: false,
      },
    })
    await flushPromises()
    const summary = wrapper.find('[data-testid="inspector-activity-summary"]')
    expect(summary.exists()).toBe(true)
    expect(summary.text()).toContain('143')
    expect(summary.text()).toContain('2')
    wrapper.unmount()
  })

  it('loads activity, sorts idle first, and shows activity bar in ExplorerQuickCatalogCard', async () => {
    const mock = createFallbackMockApi()
    mock.listServers = vi.fn().mockResolvedValue([srv])
    mock.listServerDatabases = vi.fn().mockResolvedValue([
      { id: 'db-a', server_id: 'srv-1', name: 'ActiveDB', state: 'ONLINE', accessible: true, size_mb: 50, last_seen_at: '' },
      { id: 'db-q', server_id: 'srv-1', name: 'QuietDB', state: 'ONLINE', accessible: true, size_mb: 10, last_seen_at: '' },
    ])
    mock.listServerDatabaseActivity = vi.fn().mockResolvedValue({
      'db-a': activeAct,
      'db-q': quietAct,
    })
    mock.listDatabaseCatalog = vi.fn().mockResolvedValue({
      database: { id: 'db-a', server_id: 'srv-1', name: 'ActiveDB', state: 'ONLINE', accessible: true, size_mb: 50, last_seen_at: '' },
      objects: [{ id: 'o1', database_id: 'db-a', schema_name: 'dbo', name: 'T1', object_type: 'table', row_estimate: 10, description: '', metadata_json: '' }],
      routines: [],
      foreign_keys: [],
    })
    setApiOverride(mock)

    const wrapper = mount(ExplorerQuickCatalogCard)
    await flushPromises()

    expect(wrapper.find('[data-testid="quick-catalog-db-activity-db-q"]').text()).toContain('143')
    expect(wrapper.find('[data-testid="quick-catalog-db-activity-bar"]').exists()).toBe(true)

    await wrapper.find('[data-testid="quick-catalog-db-sort"]').setValue('idle_desc')
    const chips = wrapper.findAll('[data-testid^="quick-catalog-db-db-"]')
    expect(chips[0]?.attributes('data-testid')).toBe('quick-catalog-db-db-q')
    wrapper.unmount()
  })
})
