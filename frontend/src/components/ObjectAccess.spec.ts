import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AccessByObjectPanel from './AccessByObjectPanel.vue'
import LogbookInspectorPanel from './LogbookInspectorPanel.vue'
import LogbookTreePanel from './LogbookTreePanel.vue'
import TargetAccessPanel from './TargetAccessPanel.vue'
import { resetI18nForTests, setLocale } from '../i18n'
import {
  resetApiOverride,
  setApiOverride,
  type DatabaseRecord,
  type DBObjectRecord,
  type RoutineRecord,
  type ServerView,
  type TargetAccessEntry,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'
import { buildObjectNode, buildRoutineNode } from '../utils/logbook'

const srv = { id: 'srv-1', name: 'Prod PG' } as ServerView
const db = { id: 'db-1', server_id: 'srv-1', name: 'Sales' } as DatabaseRecord

function obj(id: string, name: string, objectType: string): DBObjectRecord {
  return { id, database_id: 'db-1', schema_name: 'public', name, object_type: objectType, parent_object_id: '' } as DBObjectRecord
}

const routine = { id: 'rt-1', database_id: 'db-1', schema_name: 'public', name: 'fn_total', routine_type: 'FUNCTION' } as RoutineRecord

function entry(principal: string, permission: string, state: string, extra: Partial<TargetAccessEntry> = {}): TargetAccessEntry {
  return {
    principal: {
      id: `p-${principal}`,
      server_id: 'srv-1',
      database_id: 'db-1',
      name: principal,
      principal_type: 'SQL_USER',
      is_superuser_or_sysadmin: false,
      is_disabled: false,
      metadata_json: '',
    },
    permission: {
      id: `perm-${principal}-${permission}`,
      server_id: 'srv-1',
      database_id: 'db-1',
      principal_id: `p-${principal}`,
      scope_type: 'OBJECT_OR_COLUMN',
      object_name: 'public.orders',
      permission_name: permission,
      state,
    },
    scope: 'object',
    ...extra,
  }
}

function overrideApi(entries: TargetAccessEntry[], extra: Partial<TejonApi> = {}) {
  const queryTargetAccess = vi.fn(async (serverID: string, dbName: string, objectName: string) => ({
    server_id: serverID,
    db_name: dbName,
    object_name: objectName,
    entries,
  }))
  setApiOverride({ ...createFallbackMockApi(), queryTargetAccess, ...extra })
  return queryTargetAccess
}

describe('object access', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetI18nForTests()
    setLocale('es')
  })

  afterEach(() => {
    resetApiOverride()
    resetI18nForTests()
    vi.restoreAllMocks()
  })

  describe('LogbookTreePanel sections', () => {
    function mountTree(objects: DBObjectRecord[]) {
      return mount(LogbookTreePanel, {
        props: {
          servers: [srv],
          databasesByServer: { 'srv-1': [db] },
          catalogByDb: { 'db-1': { database: db, objects, routines: [routine] } },
          columnsByObj: {},
          annotations: [],
          dependencies: [],
          bookmarks: [],
          expandedServers: { 'srv-1': true },
          expandedDbs: { 'db-1': true },
          expandedObjs: {},
          loadingDbs: {},
          loadingObjs: {},
          selectedKey: '',
          loading: false,
        },
      })
    }

    it('lists tables, views and synonyms apart with their own counts and type badges', async () => {
      const wrapper = mountTree([
        obj('o-orders', 'orders', 'table'),
        obj('o-part', 'events', 'partitioned_table'),
        obj('o-unknown', 'legacy', ''),
        obj('o-view', 'v_sales', 'view'),
        obj('o-mv', 'mv_totals', 'materialized_view'),
        obj('o-syn', 'orders_alias', 'synonym'),
      ])

      const tables = wrapper.get('[data-testid="logbook-section-tables-db-1"]')
      expect(tables.text()).toContain('Tablas (3)')
      expect(tables.find('[data-testid="logbook-node-object-o-unknown"]').exists()).toBe(true)
      expect(tables.find('[data-testid="logbook-node-object-o-view"]').exists()).toBe(false)
      expect(tables.get('[data-testid="logbook-obj-badge-o-part"]').text()).toBe('PART')

      const views = wrapper.get('[data-testid="logbook-section-views-db-1"]')
      expect(views.text()).toContain('Vistas (2)')
      expect(views.find('[data-testid="logbook-node-object-o-view"]').exists()).toBe(true)
      expect(views.find('[data-testid="logbook-obj-badge-o-view"]').exists()).toBe(false)
      const mat = views.get('[data-testid="logbook-obj-badge-o-mv"]')
      expect(mat.text()).toBe('MAT')
      expect(mat.attributes('title')).toBe('Vista materializada')

      expect(wrapper.get('[data-testid="logbook-section-synonyms-db-1"]').text()).toContain('Sinónimos (1)')
      expect(wrapper.find('[data-testid="logbook-node-routine-rt-1"]').exists()).toBe(true)

      await views.get('[data-testid="logbook-node-object-o-mv"]').trigger('click')
      const selected = wrapper.emitted('select')?.[0]?.[0] as { objectType?: string; objectId: string }
      expect(selected.objectId).toBe('o-mv')
      expect(selected.objectType).toBe('materialized_view')
    })

    it('keeps the search filter working across sections and hides the empty ones', async () => {
      const wrapper = mountTree([obj('o-orders', 'orders', 'table'), obj('o-mv', 'mv_totals', 'materialized_view')])
      expect(wrapper.find('[data-testid="logbook-section-synonyms-db-1"]').exists()).toBe(false)

      await wrapper.get('[data-testid="logbook-tree-search"]').setValue('mv_')
      expect(wrapper.find('[data-testid="logbook-section-tables-db-1"]').exists()).toBe(false)
      expect(wrapper.get('[data-testid="logbook-section-views-db-1"]').text()).toContain('Vistas (1)')
    })
  })

  describe('TargetAccessPanel', () => {
    const props = { serverId: 'srv-1', databaseName: 'Sales', objectName: 'public.orders' }
    const rowNames = (wrapper: ReturnType<typeof mount>) =>
      wrapper.findAll('[data-testid="target-access-row"]').map((row) => row.get('strong').text())

    it('renders direct, role-inherited, implicit and DENY entries and filters them', async () => {
      const queryTargetAccess = overrideApi([
        entry('ana', 'SELECT', 'GRANT'),
        entry('carol', 'SELECT', 'GRANT', { scope: 'implicit_role', via_role: 'db_datareader' }),
        entry('luis', 'SELECT', 'GRANT', { via_role: 'rol_ventas' }),
        entry('pedro', 'DELETE', 'DENY'),
      ])
      const wrapper = mount(TargetAccessPanel, { props })
      await flushPromises()

      expect(queryTargetAccess).toHaveBeenCalledWith('srv-1', 'Sales', 'public.orders')
      const rows = wrapper.findAll('[data-testid="target-access-row"]')
      expect(rows).toHaveLength(4)
      expect(rows[0]!.text()).toContain('Sobre el objeto')
      expect(rows[1]!.text()).toContain('Implícito por rol fijo · vía rol db_datareader')
      expect(rows[2]!.text()).toContain('vía rol rol_ventas')
      expect(rows[3]!.text()).toContain('DENY')
      expect(rows[3]!.classes()).toContain('bg-red-50')
      expect(rows[0]!.classes()).not.toContain('bg-red-50')
      expect(wrapper.get('[data-testid="target-access-count"]').text()).toBe('4 de 4 accesos')
      expect(wrapper.get('[data-testid="target-access-footnote"]').text()).toContain('USAGE')

      await wrapper.get('[data-testid="target-access-filter"]').setValue('ventas')
      expect(rowNames(wrapper)).toEqual(['luis'])
      await wrapper.get('[data-testid="target-access-filter"]').setValue('')

      await wrapper.get('[data-testid="target-access-quick-deny"]').trigger('click')
      expect(rowNames(wrapper)).toEqual(['pedro'])
      await wrapper.get('[data-testid="target-access-quick-direct"]').trigger('click')
      expect(rowNames(wrapper)).toEqual(['ana', 'pedro'])

      await wrapper.setProps({ objectName: 'public.v_sales' })
      await flushPromises()
      expect(queryTargetAccess).toHaveBeenLastCalledWith('srv-1', 'Sales', 'public.v_sales')
    })

    it('pages long lists by 100', async () => {
      overrideApi(Array.from({ length: 150 }, (_, i) => entry(`user_${i}`, 'SELECT', 'GRANT')))
      const wrapper = mount(TargetAccessPanel, { props })
      await flushPromises()

      expect(wrapper.findAll('[data-testid="target-access-row"]')).toHaveLength(100)
      await wrapper.get('[data-testid="target-access-more"]').trigger('click')
      expect(wrapper.findAll('[data-testid="target-access-row"]')).toHaveLength(150)
    })

    it('shows empty and error states', async () => {
      overrideApi([])
      const empty = mount(TargetAccessPanel, { props: { ...props, kind: 'routine' as const } })
      await flushPromises()
      expect(empty.get('[data-testid="target-access-empty"]').text()).toContain('esta rutina')

      overrideApi([], { queryTargetAccess: vi.fn(async () => Promise.reject(new Error('boom'))) })
      const failed = mount(TargetAccessPanel, { props })
      await flushPromises()
      expect(failed.get('[data-testid="target-access-error"]').text()).toBe('boom')
    })

    it('ignores a slow response that arrives after a newer one', async () => {
      let resolveFirst: (entries: TargetAccessEntry[]) => void = () => {}
      const queryTargetAccess = vi
        .fn()
        .mockImplementationOnce(
          () =>
            new Promise((resolve) => {
              resolveFirst = (entries) => resolve({ server_id: '', db_name: '', object_name: '', entries })
            })
        )
        .mockImplementation(async () => ({ server_id: '', db_name: '', object_name: '', entries: [entry('nuevo', 'SELECT', 'GRANT')] }))
      setApiOverride({ ...createFallbackMockApi(), queryTargetAccess })
      const wrapper = mount(TargetAccessPanel, { props })
      await wrapper.setProps({ objectName: 'public.v_sales' })
      await flushPromises()
      resolveFirst([entry('viejo', 'SELECT', 'GRANT')])
      await flushPromises()

      expect(rowNames(wrapper)).toEqual(['nuevo'])
    })

    it('renders nothing when the API lacks the method', async () => {
      const api: Partial<TejonApi> = { ...createFallbackMockApi() }
      delete api.queryTargetAccess
      setApiOverride(api as TejonApi)
      const wrapper = mount(TargetAccessPanel, { props })
      await flushPromises()

      expect(wrapper.find('[data-testid="target-access-panel"]').exists()).toBe(false)
    })
  })

  describe('AccessByObjectPanel', () => {
    it('goes from database to object kind to search to the access list', async () => {
      const queryTargetAccess = overrideApi([entry('ana', 'EXECUTE', 'GRANT')], {
        listServerDatabases: vi.fn(async () => [db]),
        listDatabaseCatalog: vi.fn(async () => ({
          database: db,
          objects: [obj('o-orders', 'orders', 'table'), obj('o-view', 'v_sales', 'view')],
          routines: [routine, { ...routine, id: 'rt-2', name: 'sp_create_order', routine_type: 'PROCEDURE' }],
        })),
      })
      const wrapper = mount(AccessByObjectPanel, { props: { serverId: 'srv-1' } })
      await flushPromises()
      const itemNames = () => wrapper.findAll('[data-testid="access-by-object-item"]').map((item) => item.text())

      expect(itemNames()).toEqual([])
      await wrapper.get('[data-testid="access-by-object-db"]').setValue('db-1')
      await flushPromises()
      expect(itemNames()).toEqual(['public.orders'])

      await wrapper.get('[data-testid="access-by-object-kind-views"]').trigger('click')
      expect(itemNames()).toEqual(['public.v_sales'])
      await wrapper.get('[data-testid="access-by-object-kind-routines"]').trigger('click')
      expect(itemNames()).toEqual(['public.fn_total', 'public.sp_create_order'])

      await wrapper.get('[data-testid="access-by-object-search"]').setValue('CREATE')
      await new Promise((resolve) => setTimeout(resolve, 260))
      await flushPromises()
      expect(itemNames()).toEqual(['public.sp_create_order'])

      expect(wrapper.find('[data-testid="target-access-panel"]').exists()).toBe(false)
      await wrapper.get('[data-testid="access-by-object-item"]').trigger('click')
      await flushPromises()
      expect(wrapper.get('[data-testid="access-by-object-selected"]').text()).toContain('public.sp_create_order')
      expect(queryTargetAccess).toHaveBeenCalledWith('srv-1', 'Sales', 'public.sp_create_order')
      expect(wrapper.findAll('[data-testid="target-access-row"]')).toHaveLength(1)
    })
  })

  describe('LogbookInspectorPanel access section', () => {
    function mountInspector(selected: ReturnType<typeof buildObjectNode>) {
      return mount(LogbookInspectorPanel, {
        props: {
          selected,
          selectedSavedQuery: null,
          servers: [srv],
          databasesByServer: { 'srv-1': [db] },
          annotations: [],
          dependencies: [],
          bookmarks: [],
          descDraft: '',
          savingDesc: false,
          savingDep: false,
        },
      })
    }

    it('names the object type and only queries access once the section is opened', async () => {
      const queryTargetAccess = overrideApi([entry('ana', 'SELECT', 'GRANT')])
      const wrapper = mountInspector(buildObjectNode(srv, db, obj('o-mv', 'mv_totals', 'materialized_view')))
      await flushPromises()

      expect(wrapper.text()).toContain('Vista materializada')
      expect(wrapper.find('[data-testid="target-access-panel"]').exists()).toBe(false)
      expect(queryTargetAccess).not.toHaveBeenCalled()

      await wrapper.get('[data-testid="inspector-access-toggle"]').trigger('click')
      await flushPromises()
      expect(queryTargetAccess).toHaveBeenCalledWith('srv-1', 'Sales', 'public.mv_totals')
      expect(wrapper.findAll('[data-testid="target-access-row"]')).toHaveLength(1)

      await wrapper.setProps({ selected: buildRoutineNode(srv, db, routine) })
      await flushPromises()
      expect(queryTargetAccess).toHaveBeenLastCalledWith('srv-1', 'Sales', 'public.fn_total')
    })
  })
})
