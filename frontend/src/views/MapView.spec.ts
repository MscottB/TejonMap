import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import MapView from './MapView.vue'
import MapErRelationsTable from '../components/MapErRelationsTable.vue'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
  type DBObjectRecord,
  type ForeignKeyRecord,
  type GraphPayload,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function createMockApi(overrides: Partial<TejonApi> = {}): TejonApi {
  const level1Payload: GraphPayload = {
    level: 1,
    nodes: [
      {
        id: 'srv-1',
        type: 'server',
        label: 'Prod SQL 01',
        engine: 'mssql',
        provenance: 'catalog',
        data: {
          server_id: 'srv-1',
          engine_version: 'SQL Server 2019',
          engine_edition: 'Standard',
          last_audit_status: 'green',
          database_count: 1,
          databases: [{ id: 'db-1', name: 'CoreERP', state: 'ONLINE', accessible: true, size_mb: 120 }],
        },
      },
      {
        id: 'srv-2',
        type: 'server',
        label: 'Analytics PG',
        engine: 'postgres',
        provenance: 'catalog',
        data: {
          server_id: 'srv-2',
          engine_version: 'PostgreSQL 15',
          engine_edition: 'Community',
          last_audit_status: 'green',
          database_count: 1,
          databases: [{ id: 'db-2', name: 'dwh', state: 'ONLINE', accessible: true, size_mb: 450 }],
        },
      },
      {
        id: 'unmapped:lnk-1',
        type: 'unmapped',
        label: 'LEGACY_LINKED_SRV',
        engine: 'external',
        provenance: 'catalog',
        data: {
          link_id: 'lnk-1',
          source_server_id: 'srv-1',
          link_type: 'linked_server',
          provider: 'SQLNCLI',
          target_raw: '10.99.0.5\\OLD',
          target_host: '10.99.0.5',
          target_db: 'LegacyBilling',
        },
      },
    ],
    edges: [
      {
        id: 'edge:unmapped:lnk-1',
        source: 'srv-1',
        target: 'unmapped:lnk-1',
        label: 'SQLNCLI',
        provenance: 'catalog',
        dashed: true,
        data: { link_id: 'lnk-1', unmapped: true },
      },
      {
        id: 'edge:code:ref-1',
        source: 'srv-1',
        target: 'srv-2',
        label: '4part',
        provenance: 'code',
        dashed: true,
        data: { ref_id: 'ref-1' },
      },
    ],
  }

  return {
    getAppStatus: vi.fn().mockResolvedValue({
      disclaimer_accepted: true,
      disclaimer_accepted_at: '2026-12-01T00:00:00Z',
      passphrase_enabled: false,
      vault_unlocked: true,
    }),
    acceptDisclaimer: vi.fn().mockResolvedValue(undefined),
    unlockVault: vi.fn().mockResolvedValue(undefined),
    setMasterPassphrase: vi.fn().mockResolvedValue(undefined),
    listServers: vi.fn().mockResolvedValue([]),
    saveServer: vi.fn(),
    deleteServer: vi.fn(),
    testAndAuditServer: vi.fn(),
    getReadOnlyScript: vi.fn(),
    startScan: vi.fn(),
    cancelScan: vi.fn(),
    getAIConfig: vi.fn(),
    saveAIConfig: vi.fn(),
    exportTeamBundle: vi.fn(),
    previewTeamBundle: vi.fn(),
    importTeamBundle: vi.fn(),
    getGraph: vi.fn().mockResolvedValue(level1Payload),
    bindManualLink: vi.fn().mockResolvedValue({
      id: 'ml-1',
      external_link_id: 'lnk-1',
      source_server_id: 'srv-1',
      target_server_id: 'srv-2',
      target_database_id: 'db-2',
      label: 'Enlace Legacy',
      notes: 'Mapeado manualmente',
    }),
    deleteManualLink: vi.fn().mockResolvedValue(undefined),
    searchCatalog: vi.fn().mockResolvedValue({
      query: '',
      objects: [],
      columns: [],
      routines: [],
      annotations: [],
    }),
    listDatabaseCatalog: vi.fn().mockResolvedValue({
      database: {
        id: 'db-1',
        server_id: 'srv-1',
        name: 'CoreERP',
        state: 'ONLINE',
        accessible: true,
        owner: 'sa',
        collation: '',
        size_mb: 120,
        metadata_json: '{}',
        last_seen_at: '',
      },
      objects: [],
      routines: [],
    }),
    eventsOn: vi.fn().mockReturnValue(() => {}),
    ...overrides,
  }
}

describe('Task 11: MapView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('clicking an unmapped external node displays "Vincular nodo externo" and opens ManualLinkModal', async () => {
    const bindManualLink = vi.fn().mockResolvedValue({
      id: 'ml-1',
      external_link_id: 'lnk-1',
      source_server_id: 'srv-1',
      target_server_id: 'srv-2',
      target_database_id: 'db-2',
      label: 'LEGACY_LINKED_SRV',
      notes: 'Apunta a Analytics PG',
    })
    setApiOverride(createMockApi({ bindManualLink }))

    const wrapper = mount(MapView)
    await flushPromises()

    const unmappedBtn = wrapper.find('[data-testid="map-node-unmapped:lnk-1"]')
    expect(unmappedBtn.exists()).toBe(true)
    await unmappedBtn.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Vincular nodo externo')
    const modal = wrapper.find('[data-testid="manual-link-modal"]')
    expect(modal.exists()).toBe(true)

    await wrapper.find('[data-testid="manual-link-target-server"]').setValue('srv-2')
    await wrapper.find('[data-testid="manual-link-target-db"]').setValue('db-2')
    await wrapper.find('[data-testid="manual-link-notes"]').setValue('Apunta a Analytics PG')
    await wrapper.find('[data-testid="manual-link-modal"] form').trigger('submit.prevent')
    await flushPromises()

    expect(bindManualLink).toHaveBeenCalledWith(
      expect.objectContaining({
        external_link_id: 'lnk-1',
        source_server_id: 'srv-1',
        target_server_id: 'srv-2',
        target_database_id: 'db-2',
        notes: 'Apunta a Analytics PG',
      })
    )
  })

  it('displays edge provenance tags and reloads graph when session bridge filter is toggled', async () => {
    const getGraph = vi.fn().mockResolvedValue({
      level: 1,
      nodes: [
        { id: 'srv-1', type: 'server', label: 'Prod SQL 01', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 'srv-2', type: 'server', label: 'Analytics PG', engine: 'postgres', provenance: 'catalog', data: {} },
      ],
      edges: [
        {
          id: 'edge:code:ref-1',
          source: 'srv-1',
          target: 'srv-2',
          label: '4part',
          provenance: 'code',
          dashed: true,
          data: {},
        },
      ],
    })
    setApiOverride(createMockApi({ getGraph }))

    const wrapper = mount(MapView)
    await flushPromises()

    expect(wrapper.text()).toContain('code')

    const bridgeToggle = wrapper.find('[data-testid="filter-session-bridges"]')
    await bridgeToggle.setValue(true)
    await flushPromises()

    expect(getGraph).toHaveBeenLastCalledWith(
      1,
      '',
      [],
      expect.objectContaining({
        show_session_bridges: true,
      })
    )
  })

  it('supports progressive drill-down to Level 2 DB and Level 3 focused ER with collapsed partition count', async () => {
    const getGraph = vi.fn().mockImplementation(async (level: number) => {
      if (level === 2) {
        return {
          level: 2,
          nodes: [
            { id: 'db-1', type: 'database', label: 'CoreERP', engine: '', provenance: 'catalog', data: {} },
            {
              id: 'obj-orders',
              type: 'table',
              label: 'dbo.Orders',
              engine: '',
              provenance: 'catalog',
              data: { object_id: 'obj-orders', object_type: 'table' },
            },
          ],
          edges: [
            { id: 'e-1', source: 'db-1', target: 'obj-orders', label: 'contains', provenance: 'catalog', dashed: false, data: {} },
          ],
        }
      }
      if (level === 3) {
        return {
          level: 3,
          nodes: [
            {
              id: 'obj-orders',
              type: 'table',
              label: 'dbo.Orders',
              engine: '',
              provenance: 'catalog',
              data: {
                object_id: 'obj-orders',
                partition_count: 3,
                selected: true,
                columns: [{ id: 'c1', name: 'OrderId', data_type: 'bigint', is_pk: true }],
              },
            },
          ],
          edges: [],
        }
      }
      return {
        level: 1,
        nodes: [
          {
            id: 'srv-1',
            type: 'server',
            label: 'Prod SQL 01',
            engine: 'mssql',
            provenance: 'catalog',
            data: {
              server_id: 'srv-1',
              databases: [{ id: 'db-1', name: 'CoreERP', state: 'ONLINE', accessible: true, size_mb: 120 }],
            },
          },
        ],
        edges: [],
      }
    })

    setApiOverride(createMockApi({ getGraph }))
    const wrapper = mount(MapView)
    await flushPromises()

    await wrapper.find('[data-testid="map-node-srv-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="drill-db-db-1"]').trigger('click')
    await flushPromises()

    expect(getGraph).toHaveBeenCalledWith(2, 'db-1', [], expect.any(Object))
    expect(wrapper.text()).toContain('dbo.Orders')

    await wrapper.find('[data-testid="drill-er-obj-orders"]').trigger('click')
    await flushPromises()

    expect(getGraph).toHaveBeenCalledWith(3, 'db-1', ['obj-orders'], expect.any(Object))
    expect(wrapper.text()).toContain('3 particiones colapsadas')
    expect(wrapper.text()).toContain('OrderId')
  })

  it('clears focusId when adding a cross-DB table to Level 3 ER', async () => {
    const getGraph = vi.fn().mockResolvedValue({
      level: 3,
      nodes: [],
      edges: [],
    })
    const searchCatalog = vi.fn().mockResolvedValue({
      query: 'Invoices',
      objects: [
        {
          id: 'obj-invoices',
          database_id: 'db-2',
          schema_name: 'public',
          name: 'invoices',
          object_type: 'table',
          parent_object_id: '',
          row_estimate: 100,
          description: '',
          is_encrypted: false,
          metadata_json: '{}',
          content_hash: 'h2',
          last_seen_at: '',
          server_id: 'srv-2',
          server_name: 'Analytics PG',
          database_name: 'dwh',
        },
      ],
      columns: [],
      routines: [],
      annotations: [],
    })
    setApiOverride(createMockApi({ getGraph, searchCatalog }))

    const wrapper = mount(MapView)
    await flushPromises()

    await wrapper.find('[data-testid="level-btn-3"]').trigger('click')
    await flushPromises()

    // First table sets focusId to db-1
    await wrapper.find('[data-testid="er-search-input"]').setValue('Orders')
    searchCatalog.mockResolvedValueOnce({
      query: 'Orders',
      objects: [
        {
          id: 'obj-orders',
          database_id: 'db-1',
          schema_name: 'dbo',
          name: 'Orders',
          object_type: 'table',
          parent_object_id: '',
          row_estimate: 10,
          description: '',
          is_encrypted: false,
          metadata_json: '{}',
          content_hash: 'h1',
          last_seen_at: '',
          server_id: 'srv-1',
          server_name: 'Prod SQL 01',
          database_name: 'CoreERP',
        },
      ],
      columns: [],
      routines: [],
      annotations: [],
    })
    await wrapper.find('[data-testid="er-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.findAll('button').find((b) => b.text().includes('CoreERP.dbo.Orders'))!.trigger('click')
    await flushPromises()

    expect(getGraph).toHaveBeenLastCalledWith(3, 'db-1', ['obj-orders'], expect.any(Object))

    // Second table from db-2 resets focusId to ''
    await wrapper.find('[data-testid="er-search-input"]').setValue('Invoices')
    await wrapper.find('[data-testid="er-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.findAll('button').find((b) => b.text().includes('dwh.public.invoices'))!.trigger('click')
    await flushPromises()

    expect(getGraph).toHaveBeenLastCalledWith(3, '', ['obj-orders', 'obj-invoices'], expect.any(Object))
  })

  it('drops stale out-of-order loadGraph responses', async () => {
    let resolveSlow!: (val: GraphPayload) => void
    let resolveFast!: (val: GraphPayload) => void
    const slowPromise = new Promise<GraphPayload>((r) => {
      resolveSlow = r
    })
    const fastPromise = new Promise<GraphPayload>((r) => {
      resolveFast = r
    })
    const getGraph = vi
      .fn()
      .mockReturnValueOnce(slowPromise)
      .mockReturnValueOnce(fastPromise)

    setApiOverride(createMockApi({ getGraph }))
    const wrapper = mount(MapView)

    // Trigger a second loadGraph immediately while first is still pending.
    await wrapper.find('[data-testid="map-refresh-btn"]').trigger('click')

    resolveFast({
      level: 1,
      nodes: [{ id: 'srv-fresh', type: 'server', label: 'Fresh Server', engine: 'postgres', provenance: 'catalog', data: {} }],
      edges: [],
    })
    await flushPromises()
    expect(wrapper.text()).toContain('Fresh Server')

    // Stale first response arrives later and must be ignored.
    resolveSlow({
      level: 1,
      nodes: [{ id: 'srv-stale', type: 'server', label: 'Stale Server', engine: 'mssql', provenance: 'catalog', data: {} }],
      edges: [],
    })
    await flushPromises()
    expect(wrapper.text()).toContain('Fresh Server')
    expect(wrapper.text()).not.toContain('Stale Server')
  })

  it('adds server, database, and external link from MapInspectorCard to ContextBasket', async () => {
    const getGraph = vi.fn().mockImplementation(async (level: number) => {
      if (level === 2) {
        return {
          level: 2,
          nodes: [
            { id: 'db-1', type: 'database', label: 'CoreERP', engine: '', provenance: 'catalog', data: {} },
          ],
          edges: [],
        }
      }
      return {
        level: 1,
        nodes: [
          {
            id: 'srv-1',
            type: 'server',
            label: 'Prod SQL 01',
            engine: 'mssql',
            provenance: 'catalog',
            data: {
              server_id: 'srv-1',
              databases: [{ id: 'db-1', name: 'CoreERP', state: 'ONLINE', accessible: true }],
            },
          },
          {
            id: 'unmapped:lnk-1',
            type: 'unmapped',
            label: 'LEGACY_LINKED_SRV',
            engine: 'external',
            provenance: 'catalog',
            data: { link_id: 'lnk-1', source_server_id: 'srv-1' },
          },
        ],
        edges: [],
      }
    })
    setApiOverride(createMockApi({ getGraph }))

    const wrapper = mount(MapView)
    const basket = useContextBasketStore()
    await flushPromises()

    // Select server -> add server & nested db
    await wrapper.find('[data-testid="map-node-srv-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="map-add-server-basket-btn"]').trigger('click')
    await wrapper.find('[data-testid="map-add-db-basket-db-1"]').trigger('click')
    expect(basket.serverIds).toEqual(['srv-1'])
    expect(basket.databaseIds).toEqual(['db-1'])

    // Select unmapped external link -> close ManualLinkModal -> add link to basket
    await wrapper.find('[data-testid="map-node-unmapped:lnk-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="map-add-link-basket-btn"]').trigger('click')
    expect(basket.linkIds).toEqual(['lnk-1'])

    // Switch to Level 2 and select database node directly -> add database
    await wrapper.find('[data-testid="level-btn-2"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="map-node-db-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="map-add-db-basket-db-1"]').trigger('click')
    expect(basket.databaseIds).toEqual(['db-1'])
  })

  it('hides Level 2 principals by default, reveals them on toggle, and switches layout direction', async () => {
    const getGraph = vi.fn().mockImplementation(async (lvl: number) => {
      if (lvl === 2) {
        return {
          level: 2,
          nodes: [
            { id: 't1', type: 'table', label: 'public.orders', engine: 'postgres', provenance: 'catalog', data: {} },
            { id: 'p-sys', type: 'principal', label: 'pg_read_all_data', engine: 'postgres', provenance: 'catalog', data: {} },
            { id: 'p-app', type: 'principal', label: 'app_reader', engine: 'postgres', provenance: 'catalog', data: {} },
          ],
          edges: [
            { id: 'e-perm-1', source: 'p-app', target: 't1', label: 'SELECT', provenance: 'catalog', dashed: false, data: {} },
          ],
        }
      }
      return {
        level: 1,
        nodes: [
          {
            id: 'srv-1',
            type: 'server',
            label: 'PG 16',
            engine: 'postgres',
            provenance: 'catalog',
            data: { server_id: 'srv-1', databases: [{ id: 'db-1', name: 'sales', state: 'ONLINE', accessible: true }] },
          },
        ],
        edges: [],
      }
    })
    setApiOverride(createMockApi({ getGraph }))

    const wrapper = mount(MapView)
    await flushPromises()

    await wrapper.find('[data-testid="level-btn-2"]').trigger('click')
    await flushPromises()

    // Principals hidden by default on Level 2
    expect(wrapper.find('[data-testid="map-node-t1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="map-node-p-app"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="toggle-show-principals"]').element.parentElement?.textContent).toContain('(2)')

    // Toggle showPrincipals on (hideSystemPrincipals remains checked by default -> shows app_reader, hides pg_read_all_data)
    await wrapper.find('[data-testid="toggle-show-principals"]').setValue(true)
    await flushPromises()
    expect(wrapper.find('[data-testid="map-node-p-app"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="map-node-p-sys"]').exists()).toBe(false)

    // Switch layout direction LR -> TB
    const dirBtn = wrapper.find('[data-testid="map-direction-toggle"]')
    expect(dirBtn.text()).toContain('LR')
    await dirBtn.trigger('click')
    await flushPromises()
    expect(dirBtn.text()).toContain('TB')
  })

  it('navigates cleanly across levels via quick DB selector, breadcrumb, catalog quick tables, and double-click', async () => {
    const getGraph = vi.fn().mockImplementation(async (lvl: number) => {
      if (lvl === 2) {
        return {
          level: 2,
          nodes: [
            { id: 'db-1', type: 'database', label: 'CoreERP', engine: '', provenance: 'catalog', data: { database_id: 'db-1' } },
            { id: 'obj-orders', type: 'table', label: 'dbo.Orders', engine: 'mssql', provenance: 'catalog', data: { object_id: 'obj-orders', database_id: 'db-1' } },
          ],
          edges: [],
        }
      }
      if (lvl === 3) {
        return {
          level: 3,
          nodes: [
            { id: 'obj-orders', type: 'table', label: 'dbo.Orders', engine: 'mssql', provenance: 'catalog', data: { object_id: 'obj-orders', database_id: 'db-1', selected: true, columns: [] } },
          ],
          edges: [],
        }
      }
      return {
        level: 1,
        nodes: [
          {
            id: 'srv-1',
            type: 'server',
            label: 'Prod SQL 01',
            engine: 'mssql',
            provenance: 'catalog',
            data: { server_id: 'srv-1', databases: [{ id: 'db-1', name: 'CoreERP', state: 'ONLINE', accessible: true }] },
          },
        ],
        edges: [],
      }
    })
    const listDatabaseCatalog = vi.fn().mockResolvedValue({
      database: { id: 'db-1', server_id: 'srv-1', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 100, metadata_json: '{}', last_seen_at: '' },
      objects: [
        { id: 'obj-orders', database_id: 'db-1', schema_name: 'dbo', name: 'Orders', object_type: 'table', parent_object_id: '', row_estimate: 50, description: '', is_encrypted: false, metadata_json: '{}', content_hash: 'h1', last_seen_at: '' },
        { id: 'obj-part', database_id: 'db-1', schema_name: 'dbo', name: 'Orders_2025', object_type: 'table', parent_object_id: 'obj-orders', row_estimate: 5, description: '', is_encrypted: false, metadata_json: '{}', content_hash: 'h2', last_seen_at: '' },
      ],
      routines: [],
    })
    setApiOverride(createMockApi({ getGraph, listDatabaseCatalog }))

    const wrapper = mount(MapView)
    await flushPromises()

    // Quick DB dropdown is already usable from Level 1
    await wrapper.find('[data-testid="level2-db-select"]').setValue('db-1')
    await flushPromises()
    expect(getGraph).toHaveBeenCalledWith(2, 'db-1', [], expect.any(Object))
    expect(wrapper.find('[data-testid="map-breadcrumb"]').text()).toContain('CoreERP')

    // Switching Level 2 -> Level 3 keeps active DB and shows human-readable quick-pick tables
    await wrapper.find('[data-testid="level-btn-3"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="er-quick-table-obj-orders"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="er-quick-table-obj-part"]').exists()).toBe(false)

    await wrapper.find('[data-testid="er-quick-table-obj-orders"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="er-selected-chip-obj-orders"]').text()).toContain('dbo.Orders')

    // Breadcrumb returns directly to Level 1 Topology
    await wrapper.find('[data-testid="breadcrumb-level1"]').trigger('click')
    await flushPromises()
    expect(getGraph).toHaveBeenLastCalledWith(1, '', [], expect.any(Object))

    // Drill back to Level 2 and double-click table node to open Level 3 ER
    await wrapper.find('[data-testid="level2-db-select"]').setValue('db-1')
    await flushPromises()
    await wrapper.find('[data-testid="map-node-obj-orders"]').trigger('dblclick')
    await flushPromises()
    expect(getGraph).toHaveBeenLastCalledWith(3, 'db-1', ['obj-orders'], expect.any(Object))
  })

  it('opens node context menu via right-click and visible menu button with Escape dismissal', async () => {
    const getGraph = vi.fn().mockImplementation(async (lvl: number) => {
      if (lvl === 2) {
        return {
          level: 2,
          nodes: [
            { id: 'db-1', type: 'database', label: 'CoreERP', engine: '', provenance: 'catalog', data: { database_id: 'db-1' } },
            { id: 'obj-orders', type: 'table', label: 'dbo.Orders', engine: 'mssql', provenance: 'catalog', data: { object_id: 'obj-orders', database_id: 'db-1' } },
          ],
          edges: [],
        }
      }
      return {
        level: 1,
        nodes: [
          {
            id: 'srv-1',
            type: 'server',
            label: 'Prod SQL 01',
            engine: 'mssql',
            provenance: 'catalog',
            data: {
              server_id: 'srv-1',
              databases: [{ id: 'db-1', name: 'CoreERP', state: 'ONLINE', accessible: true }],
            },
          },
        ],
        edges: [],
      }
    })
    setApiOverride(createMockApi({ getGraph }))

    const wrapper = mount(MapView)
    const basket = useContextBasketStore()
    await flushPromises()

    // Right-click server opens context menu listing its databases
    await wrapper.find('[data-testid="map-node-srv-1"]').trigger('contextmenu')
    await flushPromises()
    expect(wrapper.find('[data-testid="map-context-menu"]').exists()).toBe(true)
    await wrapper.find('[data-testid="ctx-action-db-db-1"]').trigger('click')
    await flushPromises()
    expect(getGraph).toHaveBeenCalledWith(2, 'db-1', [], expect.any(Object))

    // Visible menu button on Level 2 table adds object to basket and closes on Escape
    await wrapper.find('[data-testid="node-menu-btn-obj-orders"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="map-context-menu"]').exists()).toBe(true)
    await wrapper.find('[data-testid="ctx-action-add-object-basket"]').trigger('click')
    await flushPromises()
    expect(basket.objectIds).toEqual(['obj-orders'])
    expect(wrapper.find('[data-testid="map-context-menu"]').exists()).toBe(false)

    // Reopen and verify Escape closes cleanly
    await wrapper.find('[data-testid="node-menu-btn-obj-orders"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="map-context-menu"]').exists()).toBe(true)
    await wrapper.find('[data-testid="map-context-menu"]').trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(wrapper.find('[data-testid="map-context-menu"]').exists()).toBe(false)
  })

  it('requires confirmation before deleting a manual link and omits unsupported engines from filter bar', async () => {
    const deleteManualLink = vi.fn().mockResolvedValue(undefined)
    const getGraph = vi.fn().mockResolvedValue({
      level: 1,
      nodes: [
        { id: 'srv-1', type: 'server', label: 'Prod SQL 01', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 'srv-2', type: 'server', label: 'Analytics PG', engine: 'postgres', provenance: 'catalog', data: {} },
      ],
      edges: [
        {
          id: 'edge-m-1',
          source: 'srv-1',
          target: 'srv-2',
          label: 'Manual Bridge',
          provenance: 'manual',
          dashed: false,
          data: { manual_link_id: 'ml-99' },
        },
      ],
    })
    setApiOverride(createMockApi({ getGraph, deleteManualLink }))

    const wrapper = mount(MapView)
    await flushPromises()

    expect(wrapper.text()).toContain('SQL Server')
    expect(wrapper.text()).toContain('PostgreSQL')
    expect(wrapper.text()).toContain('MySQL')
    expect(wrapper.text()).toContain('MariaDB')
    expect(wrapper.text()).not.toContain('Oracle')

    const edgeButton = wrapper.findAll('button').find((b) => b.text().includes('Manual Bridge'))
    expect(edgeButton).toBeTruthy()
    await edgeButton!.trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="delete-manual-link-btn"]').trigger('click')
    await flushPromises()
    expect(deleteManualLink).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="delete-manual-link-modal"]').exists()).toBe(true)
    await wrapper.find('[data-testid="confirm-delete-manual-link-btn"]').trigger('click')
    await flushPromises()
    expect(deleteManualLink).toHaveBeenCalledWith('ml-99')
  })

  it('B4: refreshes knownServers/dbCatalogObjects on Level 2 catalogVersion bump and falls back to Level 1 when focus DB is removed', async () => {
    const { useServersStore } = await import('../stores/servers')
    const level2Payload: GraphPayload = {
      level: 2,
      nodes: [{ id: 'obj-orders', type: 'table', label: 'dbo.Orders', engine: 'mssql', provenance: 'catalog', data: { object_id: 'obj-orders' } }],
      edges: [],
    }
    const emptyLevel1: GraphPayload = { level: 1, nodes: [], edges: [] }

    const getGraph = vi
      .fn()
      .mockImplementation(async (lvl: number) => (lvl === 2 ? level2Payload : emptyLevel1))
    const listDatabaseCatalog = vi.fn().mockResolvedValue({
      database: { id: 'db-1', server_id: 'srv-1', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 100, metadata_json: '{}', last_seen_at: '' },
      objects: [{ id: 'obj-orders', database_id: 'db-1', schema_name: 'dbo', name: 'Orders', object_type: 'table', parent_object_id: '', row_estimate: 10, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '' }],
      routines: [],
    })
    setApiOverride(createMockApi({ getGraph, listDatabaseCatalog }))

    const wrapper = mount(MapView)
    await flushPromises()

    // First load is Level 1 from default mock; override getGraph to return Level 1 with srv-1 then drill
    getGraph.mockResolvedValueOnce({
      level: 1,
      nodes: [
        {
          id: 'srv-1',
          type: 'server',
          label: 'Prod SQL 01',
          engine: 'mssql',
          provenance: 'catalog',
          data: { databases: [{ id: 'db-1', name: 'CoreERP', state: 'ONLINE', accessible: true, size_mb: 120 }] },
        },
      ],
      edges: [],
    })
    await wrapper.find('[data-testid="map-refresh-btn"]').trigger('click')
    await flushPromises()

    getGraph.mockResolvedValueOnce(level2Payload)
    await wrapper.find('[data-testid="level-btn-2"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="level-btn-2"]').classes()).toContain('bg-tejon-navy')

    // Simulate server deleted -> Level 1 returns empty -> catalogVersion bump must fall back to Level 1
    getGraph.mockResolvedValue(emptyLevel1)
    const serversStore = useServersStore()
    serversStore.bumpCatalogVersion()
    await flushPromises()

    expect(wrapper.find('[data-testid="level-btn-1"]').classes()).toContain('bg-tejon-navy')
  })

  it('groups system databases separately and filters server databases in MapInspectorCard without horizontal overflow controls', async () => {
    const serverPayload: GraphPayload = {
      level: 1,
      nodes: [
        {
          id: 'srv-1',
          type: 'server',
          label: 'Prod SQL 01',
          engine: 'mssql',
          provenance: 'catalog',
          data: {
            databases: [
              { id: 'db-core', name: 'CoreERP', state: 'ONLINE', accessible: true },
              { id: 'db-bill', name: 'BillingDB', state: 'ONLINE', accessible: true },
              { id: 'db-rep', name: 'ReportingDWH', state: 'ONLINE', accessible: true },
              { id: 'db-park', name: 'Estacionamiento', state: 'ONLINE', accessible: true },
              { id: 'db-master', name: 'master', state: 'ONLINE', accessible: true },
            ],
          },
        },
      ],
      edges: [],
    }
    setApiOverride(createMockApi({ getGraph: vi.fn().mockResolvedValue(serverPayload) }))

    const wrapper = mount(MapView)
    await flushPromises()

    await wrapper.get('[data-testid="map-node-srv-1"]').trigger('click')
    await flushPromises()

    const filterInput = wrapper.get('[data-testid="inspector-db-filter"]')
    expect(wrapper.text()).toContain('Bases de sistema (1)')

    await filterInput.setValue('Estacion')
    expect(wrapper.find('[data-testid="drill-db-db-park"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="drill-db-db-core"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="map-add-db-basket-db-park"]').exists()).toBe(true)
  })

  it('opens Logbook and creates dialect-aware SELECT draft directly from MapInspectorCard', async () => {
    const { useAppStore } = await import('../stores/app')
    const level2Payload: GraphPayload = {
      level: 2,
      nodes: [
        { id: 'db-1', type: 'database', label: 'CoreERP', engine: 'postgres', provenance: 'catalog', data: { database_id: 'db-1', server_id: 'srv-1' } },
        { id: 'obj-orders', type: 'table', label: 'public.orders', engine: 'postgres', provenance: 'catalog', data: { object_id: 'obj-orders', database_id: 'db-1', server_id: 'srv-1', database_name: 'CoreERP' } },
      ],
      edges: [],
    }
    setApiOverride(createMockApi({ getGraph: vi.fn().mockResolvedValue(level2Payload) }))

    const appStore = useAppStore()
    const wrapper = mount(MapView)
    await flushPromises()
    await wrapper.get('[data-testid="level-btn-2"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="map-node-obj-orders"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="map-create-query-btn"]').trigger('click')
    expect(appStore.activeTab).toBe('queries')
    expect(appStore.pendingQueryDraft?.sqlText).toBe('SELECT * FROM "public"."orders" LIMIT 100;')

    await wrapper.get('[data-testid="map-open-logbook-btn"]').trigger('click')
    expect(appStore.activeTab).toBe('logbook')
    expect(appStore.pendingLogbookTarget).toEqual(
      expect.objectContaining({ kind: 'object', serverId: 'srv-1', databaseId: 'db-1', objectId: 'obj-orders' })
    )
  })

  it('displays full column data types in MapInspectorCard for Level 2 fetch and Level 3 embedded columns', async () => {
    const level2Payload: GraphPayload = {
      level: 2,
      nodes: [
        { id: 'db-1', type: 'database', label: 'CoreERP', engine: 'mssql', provenance: 'catalog', data: { database_id: 'db-1', server_id: 'srv-1' } },
        { id: 'obj-orders', type: 'table', label: 'dbo.Orders', engine: 'mssql', provenance: 'catalog', data: { object_id: 'obj-orders', database_id: 'db-1', server_id: 'srv-1' } },
      ],
      edges: [],
    }
    const eightCols = [
      { id: 'c1', object_id: 'obj-orders', ordinal_pos: 1, name: 'id', data_type: 'int', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c2', object_id: 'obj-orders', ordinal_pos: 2, name: 'c2', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c3', object_id: 'obj-orders', ordinal_pos: 3, name: 'c3', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c4', object_id: 'obj-orders', ordinal_pos: 4, name: 'c4', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c5', object_id: 'obj-orders', ordinal_pos: 5, name: 'c5', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c6', object_id: 'obj-orders', ordinal_pos: 6, name: 'c6', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c7', object_id: 'obj-orders', ordinal_pos: 7, name: 'monto', data_type: 'decimal(18,2)', is_nullable: false, is_pk: false, default_expr: '0', description: '', check_or_enum_values: '' },
      { id: 'c8', object_id: 'obj-orders', ordinal_pos: 8, name: 'patente', data_type: 'varchar(64)', is_nullable: false, is_pk: false, default_expr: '', description: 'Placa', check_or_enum_values: '' },
    ]
    const level3Payload: GraphPayload = {
      level: 3,
      nodes: [
        {
          id: 'obj-orders',
          type: 'table',
          label: 'dbo.Orders',
          engine: 'mssql',
          provenance: 'catalog',
          data: { object_id: 'obj-orders', database_id: 'db-1', server_id: 'srv-1', columns: eightCols },
        },
      ],
      edges: [],
    }
    const getGraph = vi.fn().mockImplementation(async (lvl: number) => {
      if (lvl === 2) return level2Payload
      if (lvl === 3) return level3Payload
      return level2Payload
    })
    const getObjectDetail = vi.fn().mockResolvedValue({
      object: {
        id: 'obj-orders',
        database_id: 'db-1',
        schema_name: 'dbo',
        name: 'Orders',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 100,
        description: '',
        is_encrypted: false,
        metadata_json: '{}',
        content_hash: 'h1',
        last_seen_at: '2026-12-01T00:00:00Z',
      },
      database: { id: 'db-1', server_id: 'srv-1', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 10, metadata_json: '{}', last_seen_at: '2026-12-01T00:00:00Z' },
      server: { id: 'srv-1', name: 'Prod SQL 01', engine: 'mssql', engine_version: '', engine_major_version: 15, engine_edition: '', host: '10.0.0.10', port: 1433, instance_name: '', default_db: 'CoreERP', auth_mode: 'sql', username: 'ro', tls_mode: 'true', trust_server_cert: true, save_password: false, has_saved_password: false, ro_override_allowed: false, last_audit_status: 'green', last_audit_json: '', last_scanned_at: '2026-12-01T00:00:00Z', database_count: 1, scanning: false },
      columns: eightCols.slice(0, 2),
      foreign_keys: [],
      annotations: [],
    })

    setApiOverride(createMockApi({ getGraph, getObjectDetail }))

    const wrapper = mount(MapView)
    await flushPromises()
    await wrapper.get('[data-testid="level-btn-2"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="map-node-obj-orders"]').trigger('click')
    await flushPromises()

    expect(getObjectDetail).toHaveBeenCalledWith('obj-orders')
    const l2Cols = wrapper.get('[data-testid="map-inspector-columns"]')
    expect(l2Cols.text()).toContain('PK')
    expect(l2Cols.text()).toContain('int')

    await wrapper.get('[data-testid="drill-er-obj-orders"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="map-node-obj-orders"]').trigger('click')
    await flushPromises()

    // Level 3 renders all 8 embedded columns (>6) and filters by type/name
    const l3Cols = wrapper.get('[data-testid="map-inspector-columns"]')
    expect(l3Cols.text()).toContain('patente')
    expect(l3Cols.text()).toContain('varchar(64)')
    await wrapper.get('[data-testid="map-inspector-columns-filter"]').setValue('varchar(64)')
    expect(wrapper.find('[data-testid="map-inspector-columns-item-patente"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="map-inspector-columns-item-id"]').exists()).toBe(false)
  })

  it('supports Level 3 multi-views (Diagram density/layout, FK Relations table, Impact board) and large-DB smart picker', async () => {
    const orderCols = [
      { id: 'c1', object_id: 'obj-orders', ordinal_pos: 1, name: 'id', data_type: 'int', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c2', object_id: 'obj-orders', ordinal_pos: 2, name: 'customer_id', data_type: 'int', is_nullable: false, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c3', object_id: 'obj-orders', ordinal_pos: 3, name: 'c3', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c4', object_id: 'obj-orders', ordinal_pos: 4, name: 'c4', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c5', object_id: 'obj-orders', ordinal_pos: 5, name: 'c5', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c6', object_id: 'obj-orders', ordinal_pos: 6, name: 'c6', data_type: 'int', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
      { id: 'c7', object_id: 'obj-orders', ordinal_pos: 7, name: 'total_amount', data_type: 'decimal(18,2)', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
    ]
    const level3Payload: GraphPayload = {
      level: 3,
      nodes: [
        {
          id: 'obj-orders',
          type: 'table',
          label: 'dbo.Orders',
          engine: 'mssql',
          provenance: 'catalog',
          data: { object_id: 'obj-orders', database_id: 'db-1', schema_name: 'dbo', name: 'Orders', selected: true, row_estimate: 4500, columns: orderCols },
        },
        {
          id: 'obj-customers',
          type: 'table',
          label: 'crm.Customers',
          engine: 'mssql',
          provenance: 'catalog',
          data: { object_id: 'obj-customers', database_id: 'db-1', schema_name: 'crm', name: 'Customers', selected: false, row_estimate: 800, columns: [{ id: 'cc1', object_id: 'obj-customers', ordinal_pos: 1, name: 'id', data_type: 'int', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' }] },
        },
        {
          id: 'obj-items',
          type: 'table',
          label: 'dbo.OrderItems',
          engine: 'mssql',
          provenance: 'catalog',
          data: { object_id: 'obj-items', database_id: 'db-1', schema_name: 'dbo', name: 'OrderItems', selected: false, row_estimate: 19000, columns: [{ id: 'ci1', object_id: 'obj-items', ordinal_pos: 1, name: 'id', data_type: 'int', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' }] },
        },
      ],
      edges: [
        {
          id: 'fk-ord-cust-1',
          source: 'obj-orders',
          target: 'obj-customers',
          label: 'FK_Orders_Customers (customer_id -> id)',
          provenance: 'catalog',
          dashed: false,
          data: { fk_id: 'fk-ord-cust-1', constraint_name: 'FK_Orders_Customers', src_column: 'customer_id', dst_column: 'id' },
        },
        {
          id: 'fk-ord-cust-2',
          source: 'obj-orders',
          target: 'obj-customers',
          label: 'FK_Orders_BillCust (billing_customer_id -> id)',
          provenance: 'catalog',
          dashed: false,
          data: { fk_id: 'fk-ord-cust-2', constraint_name: 'FK_Orders_BillCust', src_column: 'billing_customer_id', dst_column: 'id' },
        },
        {
          id: 'fk-items-ord',
          source: 'obj-items',
          target: 'obj-orders',
          label: 'FK_Items_Orders (order_id -> id)',
          provenance: 'catalog',
          dashed: false,
          data: { fk_id: 'fk-items-ord', constraint_name: 'FK_Items_Orders', src_column: 'order_id', dst_column: 'id' },
        },
      ],
    }

    const getGraph = vi.fn().mockImplementation(async (lvl: number) => {
      if (lvl === 3) return level3Payload
      return {
        level: 1,
        nodes: [
          {
            id: 'srv-1',
            type: 'server',
            label: 'Prod SQL 01',
            engine: 'mssql',
            provenance: 'catalog',
            data: { server_id: 'srv-1', databases: [{ id: 'db-1', name: 'CoreERP', state: 'ONLINE', accessible: true }] },
          },
        ],
        edges: [],
      }
    })
    const listDatabaseCatalog = vi.fn().mockResolvedValue({
      database: { id: 'db-1', server_id: 'srv-1', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 100, metadata_json: '{}', last_seen_at: '' },
      objects: [
        { id: 'obj-orders', database_id: 'db-1', schema_name: 'dbo', name: 'Orders', object_type: 'table', parent_object_id: '', row_estimate: 4500, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '' },
        { id: 'obj-customers', database_id: 'db-1', schema_name: 'crm', name: 'Customers', object_type: 'table', parent_object_id: '', row_estimate: 800, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '' },
        { id: 'obj-items', database_id: 'db-1', schema_name: 'dbo', name: 'OrderItems', object_type: 'table', parent_object_id: '', row_estimate: 19000, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '' },
        { id: 'obj-logs', database_id: 'db-1', schema_name: 'audit', name: 'Logs', object_type: 'table', parent_object_id: '', row_estimate: 500000, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '' },
      ],
      routines: [],
      foreign_keys: [
        { id: 'fk-1', database_id: 'db-1', constraint_name: 'FK_Orders_Customers', src_object_id: 'obj-orders', src_column: 'customer_id', dst_object_id: 'obj-customers', dst_column: 'id' },
        { id: 'fk-2', database_id: 'db-1', constraint_name: 'FK_Items_Orders', src_object_id: 'obj-items', src_column: 'order_id', dst_object_id: 'obj-orders', dst_column: 'id' },
      ],
    })

    setApiOverride(createMockApi({ getGraph, listDatabaseCatalog }))
    const wrapper = mount(MapView)
    await flushPromises()

    // Select DB and enter Level 3
    await wrapper.get('[data-testid="level2-db-select"]').setValue('db-1')
    await flushPromises()
    await wrapper.get('[data-testid="level-btn-3"]').trigger('click')
    await flushPromises()

    // Smart picker filters by schema & "Solo con FK"
    await wrapper.get('[data-testid="er-quick-only-fk"]').setValue(true)
    expect(wrapper.find('[data-testid="er-quick-table-obj-logs"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="er-quick-table-obj-orders"]').exists()).toBe(true)

    await wrapper.get('[data-testid="er-quick-schema-select"]').setValue('crm')
    expect(wrapper.find('[data-testid="er-quick-table-obj-customers"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="er-quick-table-obj-orders"]').exists()).toBe(false)

    // Batch add "+ Más conectadas" calls getGraph(3, ...) once with top connected tables
    const callsBeforeBatch = getGraph.mock.calls.length
    await wrapper.get('[data-testid="er-quick-top-connected-btn"]').trigger('click')
    await flushPromises()
    expect(getGraph.mock.calls.length).toBe(callsBeforeBatch + 1)

    // Reset focus to just obj-orders for clean view assertions
    await wrapper.get('[data-testid="clear-er-objects-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="er-quick-schema-select"]').setValue('')
    await wrapper.get('[data-testid="er-quick-table-obj-orders"]').trigger('click')
    await flushPromises()

    // Diagram density: compact hides total_amount; full shows total_amount and FK badge
    await wrapper.get('[data-testid="er-density-select"]').setValue('compact')
    expect(wrapper.get('[data-testid="map-node-obj-orders"]').text()).not.toContain('total_amount')
    expect(wrapper.get('[data-testid="map-node-obj-orders"]').text()).toContain('7 cols')

    await wrapper.get('[data-testid="er-density-select"]').setValue('full')
    expect(wrapper.get('[data-testid="map-node-obj-orders"]').text()).toContain('total_amount')
    expect(wrapper.get('[data-testid="map-node-obj-orders"]').text()).toContain('FK')

    // Layout mode radial hides LR/TB toggle
    expect(wrapper.find('[data-testid="map-direction-toggle"]').exists()).toBe(true)
    await wrapper.get('[data-testid="er-layout-mode-select"]').setValue('radial')
    expect(wrapper.find('[data-testid="map-direction-toggle"]').exists()).toBe(false)

    // Switch to FK Relations table: shows all 3 individual FKs including parallel FKs
    await wrapper.get('[data-testid="er-view-mode-relations"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="er-relations-table"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="er-relation-row-fk-ord-cust-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="er-relation-row-fk-ord-cust-2"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="er-relation-row-fk-items-ord"]').exists()).toBe(true)

    // Direction filter "Entrantes" isolates OrderItems -> Orders
    await wrapper.get('[data-testid="er-relations-dir-incoming"]').trigger('click')
    expect(wrapper.find('[data-testid="er-relation-row-fk-items-ord"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="er-relation-row-fk-ord-cust-1"]').exists()).toBe(false)

    // Clicking a relation row populates MapInspectorCard
    await wrapper.get('[data-testid="er-relation-row-fk-items-ord"]').trigger('click')
    expect(wrapper.text()).toContain('FK_Items_Orders')

    // Switch to 3-column Impact board
    await wrapper.get('[data-testid="er-view-mode-impact"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="er-impact-board"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="er-impact-col-incoming"]').text()).toContain('OrderItems')
    expect(wrapper.get('[data-testid="er-impact-col-focused"]').text()).toContain('Orders')
    expect(wrapper.get('[data-testid="er-impact-col-outgoing"]').text()).toContain('Customers')

    // Expand neighbor from Impact board adds obj-customers to focus
    await wrapper.get('[data-testid="er-impact-focus-obj-customers"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="er-selected-chip-obj-customers"]').exists()).toBe(true)
  })

  describe('Level 3 scope: mark all, whole-database overview and honest status', () => {
    const table = (id: string, schema: string, name: string): DBObjectRecord => ({
      id, database_id: 'db-1', schema_name: schema, name, object_type: 'table', parent_object_id: '',
      row_estimate: 10, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '',
    })

    // Mirrors the backend: marked tables plus their direct FK neighbours, and the FKs among them.
    function mountLevel3(objects: DBObjectRecord[], fks: ForeignKeyRecord[]) {
      const getGraph = vi.fn().mockImplementation(async (lvl: number, _focus: string, ids: string[]) => {
        if (lvl !== 3) {
          return {
            level: 1,
            nodes: [{
              id: 'srv-1', type: 'server', label: 'Prod SQL 01', engine: 'mssql', provenance: 'catalog',
              data: { server_id: 'srv-1', databases: [{ id: 'db-1', name: 'CoreERP', state: 'ONLINE', accessible: true }] },
            }],
            edges: [],
          }
        }
        const keep = new Set(ids)
        for (const fk of fks) {
          if (ids.includes(fk.src_object_id)) keep.add(fk.dst_object_id)
          if (ids.includes(fk.dst_object_id)) keep.add(fk.src_object_id)
        }
        return {
          level: 3,
          nodes: objects.filter((o) => keep.has(o.id)).map((o) => ({
            id: o.id, type: 'table', label: `${o.schema_name}.${o.name}`, engine: 'mssql', provenance: 'catalog',
            data: { object_id: o.id, database_id: 'db-1', schema_name: o.schema_name, name: o.name, selected: ids.includes(o.id), columns: [] },
          })),
          edges: fks.filter((fk) => keep.has(fk.src_object_id) && keep.has(fk.dst_object_id)).map((fk) => ({
            id: fk.id, source: fk.src_object_id, target: fk.dst_object_id, label: fk.constraint_name, provenance: 'catalog', dashed: false,
            data: { fk_id: fk.id, constraint_name: fk.constraint_name, src_column: fk.src_column, dst_column: fk.dst_column },
          })),
        }
      })
      const listDatabaseCatalog = vi.fn().mockResolvedValue({
        database: { id: 'db-1', server_id: 'srv-1', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 100, metadata_json: '{}', last_seen_at: '' },
        objects,
        routines: [],
        foreign_keys: fks,
      })
      setApiOverride(createMockApi({ getGraph, listDatabaseCatalog }))
      return { wrapper: mount(MapView), getGraph }
    }

    async function enterLevel3(wrapper: ReturnType<typeof mount>): Promise<void> {
      await flushPromises()
      await wrapper.get('[data-testid="level2-db-select"]').setValue('db-1')
      await flushPromises()
      await wrapper.get('[data-testid="level-btn-3"]').trigger('click')
      await flushPromises()
    }

    const erpObjects = [
      table('obj-orders', 'dbo', 'Orders'),
      table('obj-customers', 'crm', 'Customers'),
      table('obj-items', 'dbo', 'OrderItems'),
      table('obj-logs', 'audit', 'Logs'),
    ]
    const erpFks: ForeignKeyRecord[] = [
      { id: 'fk-1', database_id: 'db-1', constraint_name: 'FK_Orders_Customers', src_object_id: 'obj-orders', src_column: 'customer_id', dst_object_id: 'obj-customers', dst_column: 'id' },
      { id: 'fk-2', database_id: 'db-1', constraint_name: 'FK_Items_Orders', src_object_id: 'obj-items', src_column: 'order_id', dst_object_id: 'obj-orders', dst_column: 'id' },
    ]
    const allIds = erpObjects.map((o) => o.id)

    it('says a partial view is partial, shows the whole database on demand and marks / unmarks all tables', async () => {
      const { wrapper, getGraph } = mountLevel3(erpObjects, erpFks)
      await enterLevel3(wrapper)

      // Nothing marked yet: the status already states the database totals and offers the overview.
      const status = () => wrapper.get('[data-testid="er-scope-status"]')
      expect(status().attributes('data-state')).toBe('partial')
      expect(status().text()).toContain('0 de 4 tablas y 0 de 2 relaciones FK')

      // One isolated table marked: still partial, and the tabs explain that the database does have FK.
      await wrapper.get('[data-testid="er-quick-table-obj-logs"]').trigger('click')
      await flushPromises()
      expect(status().text()).toContain('1 de 4 tablas y 0 de 2 relaciones FK')
      await wrapper.get('[data-testid="er-view-mode-relations"]').trigger('click')
      expect(wrapper.get('[data-testid="er-relations-empty"]').text()).toContain('la base sí tiene 2')
      await wrapper.get('[data-testid="er-view-mode-impact"]').trigger('click')
      expect(wrapper.get('[data-testid="er-impact-no-fk"]').text()).toContain('la base sí tiene 2')
      await wrapper.get('[data-testid="er-view-mode-diagram"]').trigger('click')

      // "Ver toda la base": every table (the one without FK included) and every FK, in all three tabs.
      await wrapper.get('[data-testid="er-overview-btn"]').trigger('click')
      await flushPromises()
      expect(getGraph).toHaveBeenLastCalledWith(3, 'db-1', allIds, expect.any(Object))
      expect(status().attributes('data-state')).toBe('complete')
      expect(status().text()).toContain('Vista completa: 4 tablas y 2 relaciones FK')
      expect(status().text()).toContain('1 tablas de la base no tienen ninguna relación FK')
      expect(wrapper.find('[data-testid="er-overview-btn"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="er-diagram-cap-banner"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="map-node-obj-logs"]').exists()).toBe(true)
      await wrapper.get('[data-testid="er-view-mode-relations"]').trigger('click')
      expect(wrapper.findAll('[data-testid^="er-relation-row-"]')).toHaveLength(2)
      await wrapper.get('[data-testid="er-view-mode-impact"]').trigger('click')
      expect(wrapper.get('[data-testid="er-impact-col-focused"]').text()).toContain('Logs')
      expect(wrapper.find('[data-testid="er-impact-no-fk"]').exists()).toBe(false)

      // "Desmarcar todas" empties the focus (the old testid still triggers it too).
      await wrapper.get('[data-testid="er-clear-all-btn"]').trigger('click')
      await flushPromises()
      expect(getGraph).toHaveBeenLastCalledWith(3, 'db-1', [], expect.any(Object))
      expect(status().attributes('data-state')).toBe('partial')
      expect(wrapper.find('[data-testid="clear-er-objects-btn"]').exists()).toBe(false)

      // "Marcar todas" respects the active filter and says how many it will mark.
      const selectAll = () => wrapper.get('[data-testid="er-select-all-btn"]')
      expect(selectAll().text()).toBe('Marcar todas (4)')
      await wrapper.get('[data-testid="er-quick-schema-select"]').setValue('dbo')
      expect(selectAll().text()).toBe('Marcar todas las filtradas (2)')
      await selectAll().trigger('click')
      await flushPromises()
      expect(getGraph).toHaveBeenLastCalledWith(3, 'db-1', ['obj-orders', 'obj-items'], expect.any(Object))
      expect(status().text()).toContain('3 de 4 tablas y 2 de 2 relaciones FK')

      await wrapper.get('[data-testid="er-quick-schema-select"]').setValue('')
      await selectAll().trigger('click')
      await flushPromises()
      expect(getGraph.mock.lastCall?.[2]).toHaveLength(4)
      expect(status().attributes('data-state')).toBe('complete')
    })

    it('tells a database without FK apart and announces when the diagram is capped', async () => {
      const many = Array.from({ length: 121 }, (_, i) => table(`t-${i}`, 'dbo', `T${String(i).padStart(3, '0')}`))
      const { wrapper } = mountLevel3(many, [])
      await enterLevel3(wrapper)

      const status = () => wrapper.get('[data-testid="er-scope-status"]')
      expect(status().attributes('data-state')).toBe('no_fk')
      expect(status().text()).toContain('Esta base no tiene relaciones FK declaradas')
      expect(status().text()).toContain('0 de 121 tablas')

      await wrapper.get('[data-testid="er-overview-btn"]').trigger('click')
      await flushPromises()
      expect(status().attributes('data-state')).toBe('no_fk')
      expect(status().text()).toContain('121 de 121 tablas')
      expect(wrapper.get('[data-testid="er-diagram-cap-banner"]').text()).toContain('120 de 121 tablas')
      expect(wrapper.findAll('[data-testid^="map-node-t-"]')).toHaveLength(120)
      // Only 12 chips are rendered; the rest is counted.
      expect(wrapper.findAll('[data-testid^="er-selected-chip-"]')).toHaveLength(12)
      expect(wrapper.get('[data-testid="er-selected-more"]').text()).toContain('109')

      await wrapper.get('[data-testid="er-view-mode-relations"]').trigger('click')
      expect(wrapper.find('[data-testid="er-diagram-cap-banner"]').exists()).toBe(false)
      expect(wrapper.get('[data-testid="er-relations-empty"]').text()).toContain('Esta base no tiene relaciones FK declaradas')
      await wrapper.get('[data-testid="er-view-mode-impact"]').trigger('click')
      expect(wrapper.get('[data-testid="er-impact-no-fk"]').text()).toContain('Esta base no tiene relaciones FK declaradas')
    })

    it('lists every FK of a big database in pages of 100', async () => {
      const nodes = [
        { id: 'a', type: 'table', label: 'dbo.A', engine: 'mssql', provenance: 'catalog', data: {} },
        { id: 'b', type: 'table', label: 'dbo.B', engine: 'mssql', provenance: 'catalog', data: {} },
      ]
      const edges = Array.from({ length: 150 }, (_, i) => ({
        id: `fk-${i}`, source: 'a', target: 'b', label: '', provenance: 'catalog', dashed: false,
        data: { constraint_name: `FK_${String(i).padStart(3, '0')}`, src_column: `c${i}`, dst_column: 'id' },
      }))
      const wrapper = mount(MapErRelationsTable, {
        props: { nodes, edges, selectedObjectIds: ['a', 'b'], selectedEdgeId: null, databaseFkCount: 150 },
      })

      expect(wrapper.findAll('[data-testid^="er-relation-row-"]')).toHaveLength(100)
      expect(wrapper.get('[data-testid="er-relations-page"]').text()).toBe('Página 1 de 2')
      await wrapper.get('[data-testid="er-relations-next"]').trigger('click')
      expect(wrapper.findAll('[data-testid^="er-relation-row-"]')).toHaveLength(50)

      // Narrowing the filter goes back to the first page.
      await wrapper.get('[data-testid="er-relations-filter"]').setValue('FK_00')
      expect(wrapper.findAll('[data-testid^="er-relation-row-"]')).toHaveLength(10)
      expect(wrapper.find('[data-testid="er-relations-page"]').exists()).toBe(false)
    })
  })

  it('opens SQL Cascade mode via header button and appStore deep-link intent, and returns to Level 1 cleanly', async () => {
    const { useAppStore } = await import('../stores/app')
    const getExecutionCascade = vi.fn().mockResolvedValue({
      root_id: 'obj-orders',
      root_kind: 'object',
      server_id: 'srv-1',
      server_name: 'Prod SQL 01',
      engine: 'mssql',
      direction: 'downstream',
      max_depth: 4,
      writes_only: true,
      nodes: [
        {
          id: 'object:obj-orders',
          kind: 'object',
          entity_id: 'obj-orders',
          database_id: 'db-1',
          database_name: 'CoreERP',
          schema_name: 'dbo',
          name: 'Orders',
          sub_type: 'table',
          depth: 0,
          direction: 'root',
          cross_db: false,
        },
      ],
      edges: [],
      summary: {
        total_nodes: 1,
        total_edges: 0,
        max_depth_reached: 0,
        tables_affected: 1,
        triggers_hit: 0,
        routines_hit: 0,
        cross_db_hops: 0,
        cycles_detected: 0,
        dynamic_sql_count: 0,
        encrypted_count: 0,
        truncated: false,
      },
    })
    setApiOverride(createMockApi({ getExecutionCascade }))

    const appStore = useAppStore()
    appStore.openInMapCascade({
      rootKind: 'object',
      rootId: 'obj-orders',
      rootLabel: 'dbo.Orders',
      direction: 'downstream',
      writesOnly: true,
    })

    const wrapper = mount(MapView)
    await flushPromises()

    expect(wrapper.find('[data-testid="map-cascade-view"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="level-btn-cascade"]').classes()).toContain('bg-tejon-navy')
    expect(getExecutionCascade).toHaveBeenCalledWith(
      expect.objectContaining({ root_kind: 'object', root_id: 'obj-orders' })
    )

    // Switch back to Level 1 Topology
    await wrapper.get('[data-testid="level-btn-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="map-cascade-view"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="level-btn-1"]').classes()).toContain('bg-tejon-navy')
  })

  it('exports the architecture diagram as SVG and opens Quick-Peek from a table node context menu', async () => {
    const saveTextExportFile = vi.fn().mockResolvedValue('C:\\exports\\map.svg')
    const getObjectDetail = vi.fn().mockResolvedValue({
      server: { id: 'srv-1', name: 'Prod SQL 01', engine: 'mssql' },
      database: { id: 'db-1', name: 'CoreERP' },
      object: {
        id: 'obj-customers',
        database_id: 'db-1',
        schema_name: 'dbo',
        name: 'Customers',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 50,
        description: '',
        is_encrypted: false,
        metadata_json: '{}',
        content_hash: 'h-cust',
        last_seen_at: '',
      },
      columns: [
        {
          id: 'col-1',
          object_id: 'obj-customers',
          name: 'CustomerID',
          ordinal_position: 1,
          data_type: 'int',
          is_nullable: false,
          default_value: '',
          is_primary_key: true,
          is_identity: true,
          description: '',
        },
      ],
      indexes: [],
      foreign_keys: [],
      inbound_fks: [],
      partitions: [],
      routines: [],
      annotations: [],
    })
    const getGraph = vi.fn().mockImplementation(async (lvl: number) => {
      if (lvl === 3) {
        return {
          level: 3,
          nodes: [
            {
              id: 'obj-customers',
              type: 'table',
              label: 'dbo.Customers',
              engine: 'mssql',
              provenance: 'catalog',
              data: { object_id: 'obj-customers', database_id: 'db-1', server_id: 'srv-1', columns: [] },
            },
          ],
          edges: [],
        }
      }
      return {
        level: 1,
        nodes: [
          {
            id: 'srv-1',
            type: 'server',
            label: 'Prod SQL 01',
            engine: 'mssql',
            provenance: 'catalog',
            data: { server_id: 'srv-1', databases: [{ id: 'db-1', name: 'CoreERP' }] },
          },
        ],
        edges: [],
      }
    })
    setApiOverride(createMockApi({ getGraph, saveTextExportFile, getObjectDetail }))

    const wrapper = mount(MapView)
    await flushPromises()

    // Export Level 1 diagram as SVG
    await wrapper.get('[data-testid="map-export-svg-btn"]').trigger('click')
    await flushPromises()
    expect(saveTextExportFile).toHaveBeenCalledTimes(1)
    expect(String(saveTextExportFile.mock.calls[0]?.[3])).toContain('<svg')

    // Switch to Level 3, open table context menu, and trigger Quick-Peek without leaving Level 3
    await wrapper.get('[data-testid="level-btn-3"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="node-menu-btn-obj-customers"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="ctx-action-quick-peek"]').trigger('click')
    await flushPromises()

    expect(getObjectDetail).toHaveBeenCalledWith('obj-customers')
    const modal = wrapper.get('[data-testid="map-quick-peek-modal"]')
    expect(modal.text()).toContain('CustomerID')
    expect(wrapper.get('[data-testid="level-btn-3"]').classes()).toContain('bg-tejon-navy')
  })
})
