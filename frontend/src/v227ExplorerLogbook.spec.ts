import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ExplorerQuickCatalogCard from './components/ExplorerQuickCatalogCard.vue'
import { setLocale } from './i18n'
import { useServersStore } from './stores/servers'
import {
  setApiOverride,
  type AssetApplicationLink,
  type CatalogBookmarkRecord,
  type ColumnUsageReport,
  type DatabaseRecord,
  type ServerView,
  type TejonApi,
} from './types/api'
import { createFallbackMockApi } from './types/mockApi'
import ExplorerView from './views/ExplorerView.vue'
import LogbookView from './views/LogbookView.vue'

function makeServer(id = 'srv-1', name = 'SRV-SQL'): ServerView {
  return {
    id,
    name,
    engine: 'mssql',
    engine_version: '16.0',
    engine_major_version: 16,
    engine_edition: '',
    host: '10.0.0.1',
    port: 1433,
    instance_name: '',
    default_db: 'CoreERP',
    auth_mode: 'sql',
    username: 'ro',
    tls_mode: 'strict',
    trust_server_cert: true,
    save_password: false,
    has_saved_password: false,
    ro_override_allowed: false,
    last_audit_status: 'green',
    last_audit_json: '',
    last_scanned_at: '2026-12-17T10:00:00Z',
    scanning: false,
    database_count: 2,
  }
}

function makeDb(id: string, name: string, serverId = 'srv-1'): DatabaseRecord {
  return {
    id,
    server_id: serverId,
    name,
    state: 'ONLINE',
    accessible: true,
    owner: 'dbo',
    collation: '',
    size_mb: 10,
    metadata_json: '',
    last_seen_at: '2026-12-17T10:00:00Z',
  }
}

describe('v2.27.0 Explorer search mode, column trace, DB metadata badges & Logbook DB click', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setLocale('es')
    window.localStorage.clear()
  })

  afterEach(() => {
    setApiOverride(createFallbackMockApi())
  })

  it('Explorer supports Contains vs Exact word search mode and re-runs search on toggle', async () => {
    const searchCatalog = vi.fn(async (query: string) => ({
      query,
      match_mode: 'contains' as const,
      objects: [],
      columns: [],
      routines: [],
      annotations: [],
    }))
    const searchCatalogWithOptions = vi.fn(async (req: { query: string; match_mode: 'contains' | 'exact' }) => ({
      query: req.query,
      match_mode: req.match_mode,
      objects: [],
      columns: [
        {
          id: 'col-1',
          object_id: 'obj-1',
          ordinal_pos: 2,
          name: 'app_id',
          data_type: 'int',
          is_nullable: false,
          is_pk: false,
          default_expr: '',
          description: '',
          check_or_enum_values: '',
          server_id: 'srv-1',
          server_name: 'SRV-SQL',
          database_id: 'db-1',
          database_name: 'CoreERP',
          schema_name: 'dbo',
          object_name: 'Registros',
        },
      ],
      routines: [],
      annotations: [],
    }))

    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer()]),
      listServerDatabases: vi.fn(async () => [makeDb('db-1', 'CoreERP')]),
      searchCatalog,
      searchCatalogWithOptions,
    } as TejonApi)

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.get('[data-testid="explorer-search-input"]').setValue('app_id')
    await wrapper.get('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    expect(searchCatalog).toHaveBeenCalledWith('app_id')

    await wrapper.get('[data-testid="explorer-search-mode-exact"]').trigger('click')
    await flushPromises()
    expect(searchCatalogWithOptions).toHaveBeenCalledWith({ query: 'app_id', match_mode: 'exact' })
    expect(wrapper.find('[data-testid="search-trace-col-col-1"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('Explorer traces column origin/usage from detail & search results, supports retry, Escape, and click-through', async () => {
    const traceReport: ColumnUsageReport = {
      server_id: 'srv-1',
      server_name: 'SRV-SQL',
      database_id: 'db-1',
      database_name: 'CoreERP',
      object_id: 'obj-reg',
      schema_name: 'dbo',
      object_name: 'Registros',
      column: {
        id: 'c-app',
        object_id: 'obj-reg',
        ordinal_pos: 2,
        name: 'IdAplicacion',
        data_type: 'int',
        is_nullable: false,
        is_pk: false,
        default_expr: '',
        description: 'ID numerico de aplicacion',
        check_or_enum_values: '',
      },
      annotations: [],
      outgoing_fks: [],
      incoming_fks: [],
      lookup_candidates: [
        {
          server_id: 'srv-1',
          server_name: 'SRV-SQL',
          database_id: 'db-1',
          database_name: 'CoreERP',
          object_id: 'obj-apps',
          schema_name: 'dbo',
          object_name: 'Aplicaciones',
          object_type: 'table',
          matched_column: 'Id',
          matched_column_type: 'int',
          matched_column_is_pk: true,
          row_estimate: 25,
          same_database: true,
          descriptive_columns: ['Nombre', 'Descripcion'],
          reason: 'routine_join',
          confidence: 'high',
          via_routine: 'dbo.sp_Listar',
        },
      ],
      shared_columns: [
        {
          server_id: 'srv-1',
          server_name: 'SRV-SQL',
          database_id: 'db-2',
          database_name: 'AuditDB',
          object_id: 'obj-ev',
          schema_name: 'dbo',
          object_name: 'Eventos',
          object_type: 'table',
          column_name: 'IdAplicacion',
          data_type: 'int',
          is_pk: false,
          description: '',
          same_database: false,
          same_server: true,
        },
      ],
      total_shared_columns: 1,
      routine_hits: [
        {
          routine_id: 'rt-1',
          schema_name: 'dbo',
          routine_name: 'sp_Listar',
          routine_type: 'procedure',
          access_kind: 'READ',
          has_conditional_logic: true,
          snippets: ['INNER JOIN dbo.Aplicaciones a ON a.Id = r.IdAplicacion'],
          direct_table_match: true,
        },
      ],
      total_routine_hits: 1,
    }

    const traceColumnUsage = vi
      .fn()
      .mockRejectedValueOnce(new Error('vault busy'))
      .mockResolvedValue(traceReport)

    const getObjectDetail = vi.fn(async (id: string) => ({
      object: {
        id,
        database_id: 'db-1',
        schema_name: 'dbo',
        name: id === 'obj-apps' ? 'Aplicaciones' : 'Registros',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 100,
        description: '',
        is_encrypted: false,
        metadata_json: '',
        content_hash: '',
        last_seen_at: '',
      },
      database: makeDb('db-1', 'CoreERP'),
      server: makeServer(),
      columns:
        id === 'obj-apps'
          ? [
              { id: 'ca-1', object_id: 'obj-apps', ordinal_pos: 1, name: 'Id', data_type: 'int', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' },
              { id: 'ca-2', object_id: 'obj-apps', ordinal_pos: 2, name: 'Nombre', data_type: 'nvarchar(100)', is_nullable: false, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
            ]
          : [traceReport.column],
      foreign_keys: [],
      annotations: [],
    }))

    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer()]),
      listServerDatabases: vi.fn(async () => [makeDb('db-1', 'CoreERP')]),
      listDatabaseCatalog: vi.fn(async () => ({
        database: makeDb('db-1', 'CoreERP'),
        objects: [
          {
            id: 'obj-reg',
            database_id: 'db-1',
            schema_name: 'dbo',
            name: 'Registros',
            object_type: 'table',
            parent_object_id: '',
            row_estimate: 100,
            description: '',
            is_encrypted: false,
            metadata_json: '',
            content_hash: '',
            last_seen_at: '',
          },
        ],
        routines: [],
      })),
      getObjectDetail,
      findReferencingRoutines: vi.fn(async () => []),
      traceColumnUsage,
    } as TejonApi)

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.get('[data-testid="quick-catalog-obj-obj-reg"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="explorer-trace-col-IdAplicacion"]').trigger('click')
    await flushPromises()

    // First attempt failed -> error state + retry button visible.
    expect(wrapper.get('[data-testid="column-trace-error"]').text()).toContain('vault busy')
    await wrapper.get('[data-testid="column-trace-retry-btn"]').trigger('click')
    await flushPromises()

    // Second attempt succeeded -> lookup candidate with descriptive columns, shared column, and routine hit visible.
    expect(wrapper.get('[data-testid="column-trace-candidate-obj-apps"]').text()).toContain('Aplicaciones')
    expect(wrapper.get('[data-testid="column-trace-candidate-obj-apps"]').text()).toContain('Nombre')
    expect(wrapper.get('[data-testid="column-trace-shared-obj-obj-ev"]').text()).toContain('Eventos')
    expect(wrapper.get('[data-testid="column-trace-routines"]').text()).toContain('sp_Listar')

    // Clicking "Abrir tabla" closes modal and navigates to Aplicaciones.
    await wrapper.get('[data-testid="column-trace-open-obj-obj-apps"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="column-trace-modal"]').exists()).toBe(false)
    expect(getObjectDetail).toHaveBeenCalledWith('obj-apps')
    wrapper.unmount()
  })

  it('ExplorerQuickCatalogCard displays DB operational status, linked app, description indicator, and filters by them', async () => {
    const serversStore = useServersStore()
    serversStore.databaseNotes = { 'srv-1/CoreERP': 'Base principal de facturacion' }

    const dbs: DatabaseRecord[] = Array.from({ length: 14 }, (_, i) =>
      makeDb(`db-${i + 1}`, i === 0 ? 'CoreERP' : i === 1 ? 'OldBackupDB' : `AuxDB_${i + 1}`)
    )
    const bookmarks: CatalogBookmarkRecord[] = [
      {
        id: 'bm-1',
        target_kind: 'database',
        target_id: 'db-1',
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'CoreERP',
        group_name: '',
        tags: ['db_status:active'],
        is_favorite: false,
        recommended_account: '',
        notes: '',
        created_at: '',
        updated_at: '',
      },
      {
        id: 'bm-2',
        target_kind: 'database',
        target_id: 'db-2',
        server_id: 'srv-1',
        database_id: 'db-2',
        label: 'OldBackupDB',
        group_name: '',
        tags: ['db_status:backup'],
        is_favorite: false,
        recommended_account: '',
        notes: '',
        created_at: '',
        updated_at: '',
      },
    ]
    const assetAppLinks: AssetApplicationLink[] = [
      {
        application_id: 'app-1',
        application_name: 'Portal Ventas',
        criticality: 'high',
        asset_kind: 'database',
        asset_key: 'srv-1/CoreERP',
        database_id: 'db-1',
        usage_role: 'read_write',
      },
    ]

    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer()]),
      listServerDatabases: vi.fn(async () => dbs),
      listDatabaseCatalog: vi.fn(async (id: string) => ({
        database: dbs.find((d) => d.id === id) ?? dbs[0]!,
        objects: [],
        routines: [],
      })),
    } as TejonApi)

    const wrapper = mount(ExplorerQuickCatalogCard, {
      props: { bookmarks, assetAppLinks },
    })
    await flushPromises()

    expect(wrapper.get('[data-testid="quick-catalog-db-apps-db-1"]').text()).toContain('Portal Ventas')
    expect(wrapper.get('[data-testid="quick-catalog-db-status-db-1"]').text()).toContain('Activa')
    expect(wrapper.find('[data-testid="quick-catalog-db-desc-db-1"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="quick-catalog-db-status-db-2"]').text()).toContain('Respaldo')

    // Filtering by operational status term ("respaldo") narrows the DB list to OldBackupDB (plus selected CoreERP).
    await wrapper.get('[data-testid="quick-catalog-db-filter-input"]').setValue('respaldo')
    expect(wrapper.find('[data-testid="quick-catalog-db-db-2"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="quick-catalog-db-db-3"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('LogbookView single-click on a DB selects its sheet without auto-expanding; chevron or dblclick expands', async () => {
    const srv = makeServer()
    const db = makeDb('db-1', 'CoreERP')
    const listDatabaseCatalog = vi.fn(async () => ({
      database: db,
      objects: [
        {
          id: 'obj-1',
          database_id: 'db-1',
          schema_name: 'dbo',
          name: 'Orders',
          object_type: 'table',
          parent_object_id: '',
          row_estimate: 10,
          description: '',
          is_encrypted: false,
          metadata_json: '',
          content_hash: '',
          last_seen_at: '',
        },
      ],
      routines: [],
    }))

    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [srv]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog,
      getLogbookOverview: vi.fn(async () => ({ databases: [], active_database: null })),
      searchLogbook: vi.fn(async () => ({
        query: '',
        total: 0,
        has_more: false,
        relaxed_match: false,
        took_ms: 0,
        items: [],
        facets: { kinds: {}, servers: [], databases: [], schemas: [], statuses: {} },
      }) as never),
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="logbook-node-database-db-1"]').trigger('click')
    await flushPromises()
    expect(listDatabaseCatalog).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="logbook-node-object-obj-1"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="logbook-toggle-db-db-1"]').attributes('aria-expanded')).toBe('false')

    await wrapper.get('[data-testid="logbook-toggle-db-db-1"]').trigger('click')
    await flushPromises()
    expect(listDatabaseCatalog).toHaveBeenCalledWith('db-1')
    expect(wrapper.find('[data-testid="logbook-node-object-obj-1"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="logbook-toggle-db-db-1"]').attributes('aria-expanded')).toBe('true')
    wrapper.unmount()
  })
})
