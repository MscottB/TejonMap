import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import MapView from './MapView.vue'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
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
})
