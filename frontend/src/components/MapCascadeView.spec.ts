import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import MapCascadeView from './MapCascadeView.vue'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { resetApiOverride, setApiOverride, type CascadeResult } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

const sampleCascade: CascadeResult = {
  root_id: 'obj-orders',
  root_kind: 'object',
  server_id: 'srv-1',
  server_name: 'ProdSQL',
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
    {
      id: 'routine:tr-orders',
      kind: 'routine',
      entity_id: 'tr-orders',
      database_id: 'db-1',
      database_name: 'CoreERP',
      schema_name: 'dbo',
      name: 'tr_Orders_Audit',
      sub_type: 'TRIGGER',
      depth: 1,
      direction: 'downstream',
      cross_db: false,
      trigger_event: 'AFTER INSERT, UPDATE',
      has_dynamic_sql: true,
    },
    {
      id: 'object:obj-audit',
      kind: 'object',
      entity_id: 'obj-audit',
      database_id: 'db-2',
      database_name: 'AuditDB',
      schema_name: 'dbo',
      name: 'AuditLog',
      sub_type: 'table',
      depth: 2,
      direction: 'downstream',
      cross_db: true,
      applications: [{ id: 'app-audit', name: 'Portal Auditoría', criticality: 'critical', usage_role: 'write' }],
    },
  ],
  edges: [
    {
      id: 'e1',
      source: 'object:obj-orders',
      target: 'routine:tr-orders',
      edge_kind: 'triggers',
      label: 'AFTER INSERT, UPDATE',
      cross_db: false,
    },
    {
      id: 'e2',
      source: 'routine:tr-orders',
      target: 'object:obj-audit',
      edge_kind: 'writes',
      label: 'INSERT',
      cross_db: true,
    },
  ],
  impacted_apps: [
    {
      id: 'app-audit',
      name: 'Portal Auditoría',
      kind: 'application',
      criticality: 'critical',
      match_scope: 'direct',
      matched_nodes: ['AuditDB.dbo.AuditLog'],
    },
  ],
  summary: {
    total_nodes: 3,
    total_edges: 2,
    max_depth_reached: 2,
    tables_affected: 2,
    triggers_hit: 1,
    routines_hit: 0,
    cross_db_hops: 1,
    cycles_detected: 0,
    dynamic_sql_count: 1,
    encrypted_count: 0,
    truncated: false,
  },
}

describe('MapCascadeView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('loads cascade from initialIntent, supports inspector reroot/explorer/basket actions, and updates filters', async () => {
    const getExecutionCascade = vi.fn().mockResolvedValue(sampleCascade)
    setApiOverride({ ...createFallbackMockApi(), getExecutionCascade })

    const basket = useContextBasketStore()
    const wrapper = mount(MapCascadeView, {
      props: {
        initialIntent: {
          rootKind: 'object',
          rootId: 'obj-orders',
          rootLabel: 'dbo.Orders',
          direction: 'downstream',
          writesOnly: true,
        },
      },
    })
    await flushPromises()

    expect(getExecutionCascade).toHaveBeenCalledWith(
      expect.objectContaining({
        root_kind: 'object',
        root_id: 'obj-orders',
        direction: 'downstream',
        writes_only: true,
      })
    )
    expect(wrapper.get('[data-testid="map-cascade-summary"]').text()).toContain('2 tablas afectadas')
    expect(wrapper.get('[data-testid="map-cascade-summary"]').text()).toContain('1 con SQL dinámico')

    // Click a node in the inspector quick list to inspect it
    const triggerBtn = wrapper.findAll('[data-testid="map-cascade-inspector"] button').find((b) => b.text().includes('tr_Orders_Audit'))
    expect(triggerBtn).toBeTruthy()
    await triggerBtn!.trigger('click')
    await flushPromises()

    // Open in Explorer emits ExplorerTargetIntent
    await wrapper.get('[data-testid="map-cascade-open-explorer-btn"]').trigger('click')
    expect(wrapper.emitted('open-explorer')?.[0]?.[0]).toEqual(
      expect.objectContaining({ kind: 'routine', id: 'tr-orders', databaseName: 'CoreERP' })
    )

    // Reroot cascade on the trigger
    await wrapper.get('[data-testid="map-cascade-reroot-btn"]').trigger('click')
    await flushPromises()
    expect(getExecutionCascade).toHaveBeenLastCalledWith(
      expect.objectContaining({ root_kind: 'routine', root_id: 'tr-orders' })
    )

    // Send whole cascade to AI Context Basket
    await wrapper.get('[data-testid="map-cascade-send-basket-btn"]').trigger('click')
    expect(basket.objectIds).toEqual(['obj-orders', 'obj-audit'])
    expect(basket.routineIds).toEqual(['tr-orders'])
    expect(wrapper.emitted('basket-notice')?.[0]?.[0]).toContain('2')
  })

  it('searches catalog to pick a root item when opened without initialIntent', async () => {
    const getExecutionCascade = vi.fn().mockResolvedValue(sampleCascade)
    const searchCatalog = vi.fn().mockResolvedValue({
      query: 'Orders',
      objects: [
        {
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
          last_seen_at: '',
          server_id: 'srv-1',
          server_name: 'ProdSQL',
          database_name: 'CoreERP',
        },
      ],
      columns: [],
      routines: [],
      annotations: [],
    })
    setApiOverride({ ...createFallbackMockApi(), getExecutionCascade, searchCatalog })

    const wrapper = mount(MapCascadeView, { props: { initialIntent: null } })
    await flushPromises()
    expect(wrapper.find('[data-testid="map-cascade-empty-prompt"]').exists()).toBe(true)

    await wrapper.get('[data-testid="map-cascade-search-input"]').setValue('Orders')
    await wrapper.get('[data-testid="map-cascade-search-btn"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="cascade-pick-obj-obj-orders"]').trigger('click')
    await flushPromises()
    expect(getExecutionCascade).toHaveBeenCalledWith(
      expect.objectContaining({ root_kind: 'object', root_id: 'obj-orders' })
    )

    // Click impacted application pill -> opens Applications module for that app
    const appStore = useAppStore()
    expect(wrapper.get('[data-testid="map-cascade-impacted-apps"]').text()).toContain('Portal Auditoría')
    await wrapper.get('[data-testid="map-cascade-impacted-app-app-audit"]').trigger('click')
    expect(appStore.activeTab).toBe('applications')
    expect(appStore.pendingApplicationId).toBe('app-audit')
  })

  it('opens Quick-Peek modal for tables and routines and exports SVG diagram', async () => {
    const getExecutionCascade = vi.fn().mockResolvedValue(sampleCascade)
    const getObjectDetail = vi.fn().mockResolvedValue({
      server: { id: 'srv-1', name: 'ProdSQL', engine: 'mssql' },
      database: { id: 'db-1', name: 'CoreERP' },
      object: {
        id: 'obj-orders',
        database_id: 'db-1',
        schema_name: 'dbo',
        name: 'Orders',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 420,
        description: '',
        is_encrypted: false,
        metadata_json: '{}',
        content_hash: 'h1',
        last_seen_at: '',
      },
      columns: [
        {
          id: 'c1',
          object_id: 'obj-orders',
          name: 'OrderID',
          ordinal_position: 1,
          data_type: 'int',
          is_nullable: false,
          default_value: '',
          is_primary_key: true,
          is_identity: true,
          description: '',
        },
        {
          id: 'c2',
          object_id: 'obj-orders',
          name: 'TotalAmount',
          ordinal_position: 2,
          data_type: 'decimal(18,2)',
          is_nullable: false,
          default_value: '0',
          is_primary_key: false,
          is_identity: false,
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
    const getRoutineDetail = vi.fn().mockResolvedValue({
      id: 'tr-orders',
      database_id: 'db-1',
      schema_name: 'dbo',
      name: 'tr_Orders_Audit',
      routine_type: 'TRIGGER',
      definition: 'CREATE TRIGGER dbo.tr_Orders_Audit ON dbo.Orders AFTER INSERT AS BEGIN INSERT INTO AuditDB.dbo.AuditLog SELECT 1 END',
      is_encrypted: false,
      parameter_summary: '',
      content_hash: 'h-tr',
      last_seen_at: '',
    })
    const saveTextExportFile = vi.fn().mockResolvedValue('C:\\exports\\cascade.svg')

    setApiOverride({
      ...createFallbackMockApi(),
      getExecutionCascade,
      getObjectDetail,
      getRoutineDetail,
      saveTextExportFile,
    })

    const wrapper = mount(MapCascadeView, {
      props: {
        initialIntent: {
          rootKind: 'object',
          rootId: 'obj-orders',
          rootLabel: 'dbo.Orders',
        },
      },
    })
    await flushPromises()

    // Select table node in inspector -> open Quick-Peek
    const ordersBtn = wrapper.findAll('[data-testid="map-cascade-inspector"] button').find((b) => b.text().includes('Orders'))
    expect(ordersBtn).toBeTruthy()
    await ordersBtn!.trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="map-cascade-quick-peek-btn"]').trigger('click')
    await flushPromises()

    expect(getObjectDetail).toHaveBeenCalledWith('obj-orders')
    const modal = wrapper.get('[data-testid="map-quick-peek-modal"]')
    expect(modal.text()).toContain('OrderID')
    expect(modal.text()).toContain('TotalAmount')

    // Close Quick-Peek and test SVG export
    await wrapper.get('[data-testid="quick-peek-close-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="map-quick-peek-modal"]').exists()).toBe(false)

    await wrapper.get('[data-testid="map-cascade-export-svg"]').trigger('click')
    await flushPromises()
    expect(saveTextExportFile).toHaveBeenCalledTimes(1)
    const svgContent = saveTextExportFile.mock.calls[0]?.[3] as string
    expect(svgContent).toContain('<svg')
    expect(svgContent).toContain('Orders')
  })
})
