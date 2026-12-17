import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import MapInspectorCard from './components/MapInspectorCard.vue'
import MapView from './views/MapView.vue'
import { useServersStore } from './stores/servers'
import { setLocale } from './i18n'
import { setApiOverride, type GraphPayload, type TejonApi } from './types/api'
import { createFallbackMockApi } from './types/mockApi'
import { filterGraphForView } from './utils/graphLayout'

vi.mock('@vue-flow/core', () => ({
  VueFlow: defineComponent({
    name: 'VueFlowStub',
    props: {
      nodes: { type: Array, default: () => [] },
      edges: { type: Array, default: () => [] },
    },
    setup(props, { slots }) {
      return () =>
        h(
          'div',
          { 'data-testid': 'vue-flow-stub' },
          (props.nodes as Array<{ id: string; data?: unknown }>).map((n) =>
            h('div', { key: n.id, 'data-node-id': n.id }, slots['node-tejon']?.({ data: n.data }))
          )
        )
    },
  }),
  Handle: defineComponent({ name: 'HandleStub', setup: () => () => h('span') }),
  Position: { Left: 'left', Right: 'right', Top: 'top', Bottom: 'bottom' },
  MarkerType: { ArrowClosed: 'arrowclosed' },
}))

function createGraphPayload(overrides?: Partial<GraphPayload>): GraphPayload {
  return {
    level: 1,
    nodes: [
      {
        id: 'srv-1',
        type: 'server',
        label: 'cuenta admin 147',
        engine: 'mssql',
        provenance: 'catalog',
        data: {
          databases: [
            { id: 'db-a', name: 'AppGestionCamionetasBD', state: 'ONLINE' },
            { id: 'db-pacs', name: 'PACS', state: 'ONLINE' },
            { id: 'db-zona', name: 'ZONA_INDUSTRIAL_DESA', state: 'ONLINE' },
            { id: 'db-4', name: 'DB_Four', state: 'ONLINE' },
            { id: 'db-5', name: 'DB_Five', state: 'ONLINE' },
            { id: 'db-6', name: 'DB_Six', state: 'ONLINE' },
            { id: 'db-7', name: 'DB_Seven', state: 'ONLINE' },
            { id: 'db-8', name: 'DB_Eight', state: 'ONLINE' },
            { id: 'db-9', name: 'DB_Nine', state: 'ONLINE' },
          ],
        },
      },
      { id: 'srv-2', type: 'server', label: 'sql-destino', engine: 'mssql', provenance: 'catalog', data: { databases: [] } },
      { id: 'srv-3', type: 'server', label: 'sql-suelto', engine: 'postgres', provenance: 'catalog', data: { databases: [] } },
    ],
    edges: [
      {
        id: 'edge-1',
        source: 'srv-1',
        target: 'srv-2',
        label: 'linked',
        provenance: 'catalog',
        dashed: false,
        data: {},
      },
    ],
    available_unmapped_count: 2,
    available_session_bridge_count: 3,
    ...overrides,
  }
}

describe('v2.29.0 Architecture Map DB metadata & filter defaults', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setLocale('es')
    window.localStorage.clear()
  })

  afterEach(() => {
    setApiOverride(createFallbackMockApi())
  })

  it('defaults all three overlay/isolation toggles to unchecked and shows availability badges with counts', async () => {
    const getGraph = vi.fn().mockResolvedValue(createGraphPayload())
    setApiOverride({
      ...createFallbackMockApi(),
      getGraph,
      listCatalogBookmarks: vi.fn().mockResolvedValue([]),
      listAllApplicationAssetLinks: vi.fn().mockResolvedValue([]),
    } as TejonApi)

    const wrapper = mount(MapView)
    await flushPromises()

    expect(getGraph).toHaveBeenCalledWith(1, '', [], {
      engines: [],
      provenances: [],
      show_session_bridges: false,
      show_unmapped_nodes: false,
    })

    const unmappedInput = wrapper.get('[data-testid="filter-unmapped-nodes"]').element as HTMLInputElement
    const sessionInput = wrapper.get('[data-testid="filter-session-bridges"]').element as HTMLInputElement
    const isolatedInput = wrapper.get('[data-testid="toggle-hide-isolated"]').element as HTMLInputElement

    expect(unmappedInput.checked).toBe(false)
    expect(sessionInput.checked).toBe(false)
    expect(isolatedInput.checked).toBe(false)

    expect(wrapper.get('[data-testid="filter-unmapped-available"]').text()).toBe('2')
    expect(wrapper.get('[data-testid="filter-session-available"]').text()).toBe('3')
    expect(wrapper.get('[data-testid="filter-isolated-available"]').text()).toBe('1')
  })

  it('omits availability badges when counts are zero', async () => {
    const getGraph = vi.fn().mockResolvedValue(
      createGraphPayload({
        edges: [],
        available_unmapped_count: 0,
        available_session_bridge_count: 0,
      })
    )
    setApiOverride({
      ...createFallbackMockApi(),
      getGraph,
      listCatalogBookmarks: vi.fn().mockResolvedValue([]),
      listAllApplicationAssetLinks: vi.fn().mockResolvedValue([]),
    } as TejonApi)

    const wrapper = mount(MapView)
    await flushPromises()

    expect(wrapper.find('[data-testid="filter-unmapped-available"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="filter-session-available"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="filter-isolated-available"]').exists()).toBe(false)
  })

  it('shows operational status, colored marker dot, linked app, and note icon in MapContextMenu DB list, sorted marked-first and searchable by app/status', async () => {
    const serversStore = useServersStore()
    serversStore.databaseNotes = {
      'srv-1/PACS': 'Base principal de Capital Humano',
      'srv-1/ZONA_INDUSTRIAL_DESA': 'Entorno de desarrollo',
    }

    setApiOverride({
      ...createFallbackMockApi(),
      getGraph: vi.fn().mockResolvedValue(createGraphPayload()),
      listCatalogBookmarks: vi.fn().mockResolvedValue([
        {
          id: 'bm-pacs',
          target_kind: 'database',
          target_id: 'db-pacs',
          server_id: 'srv-1',
          database_id: 'db-pacs',
          label: 'PACS',
          is_favorite: false,
          recommended_account: '',
          notes: '',
          tags: ['marker:critical', 'db_status:active'],
          group_name: '',
          created_at: '',
          updated_at: '',
        },
        {
          id: 'bm-zona',
          target_kind: 'database',
          target_id: 'db-zona',
          server_id: 'srv-1',
          database_id: 'db-zona',
          label: 'ZONA_INDUSTRIAL_DESA',
          is_favorite: false,
          recommended_account: '',
          notes: '',
          tags: ['marker:important', 'db_status:backup', 'app:Ingreso Area'],
          group_name: '',
          created_at: '',
          updated_at: '',
        },
      ]),
      listAllApplicationAssetLinks: vi.fn().mockResolvedValue([
        {
          application_id: 'app-1',
          application_name: 'Capital Humano',
          asset_kind: 'database',
          asset_key: 'srv-1/PACS',
          usage_role: 'primary',
          criticality: 'high',
        },
      ]),
    } as TejonApi)

    const wrapper = mount(MapView)
    await flushPromises()

    // Open server context menu via node menu button
    await wrapper.get('[data-testid="node-menu-btn-srv-1"]').trigger('click')
    await flushPromises()

    const dbButtons = wrapper.findAll('[data-testid^="ctx-action-db-"]')
    expect(dbButtons.length).toBe(9)
    // Marked DBs sorted before unmarked alphabetical DBs
    expect(dbButtons[0]?.attributes('data-testid')).toBe('ctx-action-db-db-pacs')
    expect(dbButtons[1]?.attributes('data-testid')).toBe('ctx-action-db-db-zona')
    expect(dbButtons[2]?.attributes('data-testid')).toBe('ctx-action-db-db-a')

    // Badges, marker dot, app suffix, and note icon
    expect(wrapper.get('[data-testid="ctx-app-db-db-pacs"]').text()).toContain('Capital Humano')
    expect(wrapper.get('[data-testid="ctx-status-db-db-pacs"]').text()).toBe('Activa')
    expect(wrapper.get('[data-testid="ctx-marker-db-db-pacs"]').classes()).toContain('bg-rose-600')
    expect(wrapper.find('[data-testid="ctx-note-db-db-pacs"]').exists()).toBe(true)

    expect(wrapper.get('[data-testid="ctx-app-db-db-zona"]').text()).toContain('Ingreso Area')
    expect(wrapper.get('[data-testid="ctx-status-db-db-zona"]').text()).toBe('Respaldo / Backup')
    expect(wrapper.get('[data-testid="ctx-marker-db-db-zona"]').classes()).toContain('bg-amber-500')

    // Search by linked application name
    const searchInput = wrapper.get('[data-testid="ctx-menu-search"]')
    await searchInput.setValue('Capital Humano')
    expect(wrapper.findAll('[data-testid^="ctx-action-db-"]').map((b) => b.attributes('data-testid'))).toEqual([
      'ctx-action-db-db-pacs',
    ])

    // Search by operational status
    await searchInput.setValue('Respaldo')
    expect(wrapper.findAll('[data-testid^="ctx-action-db-"]').map((b) => b.attributes('data-testid'))).toEqual([
      'ctx-action-db-db-zona',
    ])
  })

  it('displays status badge, marker dot, app suffix, and note icon in MapInspectorCard server DB list', () => {
    const serversStore = useServersStore()
    serversStore.databaseNotes = { 'srv-1/PACS': 'Base RRHH' }

    const wrapper = mount(MapInspectorCard, {
      props: {
        level: 1,
        nodesCount: 1,
        edges: [],
        selectedNode: {
          id: 'srv-1',
          type: 'server',
          label: 'cuenta admin 147',
          engine: 'mssql',
          provenance: 'catalog',
          data: {
            databases: [
              { id: 'db-a', name: 'AppGestion', state: 'ONLINE' },
              { id: 'db-pacs', name: 'PACS', state: 'ONLINE' },
            ],
          },
        },
        selectedEdge: null,
        level2TableNodes: [],
        nodeLabelsById: {},
        bookmarks: [
          {
            id: 'bm-pacs',
            target_kind: 'database',
            target_id: 'db-pacs',
            server_id: 'srv-1',
            database_id: 'db-pacs',
            label: 'PACS',
            is_favorite: false,
            recommended_account: '',
            notes: '',
            tags: ['marker:critical', 'db_status:active'],
            group_name: '',
            created_at: '',
            updated_at: '',
          },
        ],
        assetAppLinks: [
          {
            application_id: 'app-1',
            application_name: 'Capital Humano',
            asset_kind: 'database',
            asset_key: 'srv-1/PACS',
            usage_role: 'primary',
            criticality: 'high',
          },
        ],
      },
    })

    const drillButtons = wrapper.findAll('[data-testid^="drill-db-"]')
    expect(drillButtons.map((b) => b.attributes('data-testid'))).toEqual(['drill-db-db-pacs', 'drill-db-db-a'])
    expect(wrapper.get('[data-testid="inspector-db-app-db-pacs"]').text()).toContain('Capital Humano')
    expect(wrapper.get('[data-testid="inspector-db-status-db-pacs"]').text()).toBe('Activa')
    expect(wrapper.get('[data-testid="inspector-db-marker-db-pacs"]').classes()).toContain('bg-rose-600')
    expect(wrapper.find('[data-testid="inspector-db-note-db-pacs"]').exists()).toBe(true)
  })

  it('computes availableIsolatedCount in filterGraphForView regardless of hideIsolatedNodes', () => {
    const payload = createGraphPayload()
    const shown = filterGraphForView(payload, {
      level: 1,
      showPrincipals: false,
      hideSystemPrincipals: true,
      hideIsolatedNodes: false,
    })
    expect(shown.availableIsolatedCount).toBe(1)
    expect(shown.hiddenIsolatedCount).toBe(0)
    expect(shown.payload.nodes.length).toBe(3)

    const hidden = filterGraphForView(payload, {
      level: 1,
      showPrincipals: false,
      hideSystemPrincipals: true,
      hideIsolatedNodes: true,
    })
    expect(hidden.availableIsolatedCount).toBe(1)
    expect(hidden.hiddenIsolatedCount).toBe(1)
    expect(hidden.payload.nodes.length).toBe(2)

    const noEdges = filterGraphForView(createGraphPayload({ edges: [] }), {
      level: 1,
      showPrincipals: false,
      hideSystemPrincipals: true,
      hideIsolatedNodes: false,
    })
    expect(noEdges.availableIsolatedCount).toBe(0)
  })
})
