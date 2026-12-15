import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetI18nForTests, setLocale } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import { useServersStore } from '../stores/servers'
import {
  resetApiOverride,
  setApiOverride,
  type ApplicationAssetSuggestion,
  type ApplicationCoverageReport,
  type ApplicationDetailView,
  type ApplicationRecord,
  type SaveApplicationAssetsRequest,
  type SaveApplicationRequest,
  type ServerView,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'
import ApplicationsView from './ApplicationsView.vue'

function makeApp(overrides: Partial<ApplicationRecord> = {}): ApplicationRecord {
  return {
    id: 'app-1',
    name: 'Portal Facturación',
    slug: 'portal-facturacion',
    kind: 'application',
    environment: 'production',
    criticality: 'critical',
    lifecycle: 'active',
    owner: 'Equipo Finanzas',
    repo_url: 'https://git.corp.local/facturacion',
    tags: ['ERP', 'DTE'],
    notes: 'Emisión de facturas electrónicas.',
    asset_count: 2,
    created_at: '2026-12-15T10:00:00Z',
    updated_at: '2026-12-15T10:00:00Z',
    ...overrides,
  }
}

function makeDetail(app: ApplicationRecord): ApplicationDetailView {
  return {
    application: app,
    assets: [
      {
        id: 'aa-1',
        application_id: app.id,
        asset_kind: 'object',
        asset_key: 'srv-1/FacturacionBD/dbo.Facturas',
        display_name: 'dbo.Facturas',
        usage_role: 'read_write',
        notes: 'Tabla principal',
        created_at: '2026-12-15T10:00:00Z',
        updated_at: '2026-12-15T10:00:00Z',
        resolved: true,
        server_id: 'srv-1',
        server_name: 'SQL-PROD-01',
        engine: 'mssql',
        database_id: 'db-1',
        database_name: 'FacturacionBD',
        object_id: 'obj-1',
        object_type: 'TABLE',
        shared_with_apps: [
          { id: 'app-2', name: 'ERP Contabilidad', criticality: 'high', usage_role: 'read' },
        ],
      },
      {
        id: 'aa-2',
        application_id: app.id,
        asset_kind: 'external',
        asset_key: 'API SII',
        display_name: 'API SII',
        usage_role: 'uses',
        notes: '',
        created_at: '2026-12-15T10:00:00Z',
        updated_at: '2026-12-15T10:00:00Z',
        resolved: true,
        shared_with_apps: [],
      },
    ],
    summary: {
      total_assets: 2,
      server_count: 0,
      database_count: 0,
      object_count: 1,
      routine_count: 0,
      principal_count: 0,
      external_count: 1,
      unresolved_count: 0,
      shared_asset_count: 1,
    },
  }
}

describe('ApplicationsView', () => {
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

  it('lists applications, renders detail sub-tabs, sends footprint to AI Context, and runs offline discovery', async () => {
    const app1 = makeApp()
    const saveAppSpy = vi.fn(async (req: SaveApplicationRequest) =>
      makeApp({ id: 'app-new', name: req.name, slug: 'app-camionetas', asset_count: 0 })
    )
    const saveAssetsSpy = vi.fn(async (req: SaveApplicationAssetsRequest) =>
      req.items.map((it, idx) => ({
        id: `saved-${idx}`,
        application_id: req.application_id,
        asset_kind: it.asset_kind,
        asset_key: it.asset_key,
        display_name: it.display_name,
        usage_role: it.usage_role,
        notes: it.notes,
        created_at: '2026-12-15T10:00:00Z',
        updated_at: '2026-12-15T10:00:00Z',
      }))
    )
    const suggestions: ApplicationAssetSuggestion[] = [
      {
        asset_kind: 'routine',
        asset_key: 'srv-1/FacturacionBD/dbo.sp_EmitirFactura',
        display_name: 'dbo.sp_EmitirFactura',
        server_name: 'SQL-PROD-01',
        database_name: 'FacturacionBD',
        suggested_role: 'execute',
        confidence: 'high',
        reason_code: 'annotation_match',
        reason_detail: 'facturacion',
      },
    ]

    const base = createFallbackMockApi()
    const customApi: TejonApi = {
      ...base,
      listApplications: vi.fn(async () => [app1]),
      getApplicationDetail: vi.fn(async () => makeDetail(app1)),
      saveApplication: saveAppSpy,
      saveApplicationAssets: saveAssetsSpy,
      suggestApplicationAssets: vi.fn(async () => suggestions),
      listServers: vi.fn(async () => []),
    }
    setApiOverride(customApi)

    const serversStore = useServersStore()
    serversStore.servers = []

    const wrapper = mount(ApplicationsView)
    await flushPromises()

    expect(wrapper.find('[data-testid="app-detail-title"]').text()).toBe('Portal Facturación')
    expect(wrapper.findAll('[data-testid="app-asset-row"]')).toHaveLength(2)

    // Switch to Discover tab, run offline analyzer, select & apply suggestion.
    await wrapper.find('[data-testid="app-tab-discover"]').trigger('click')
    await wrapper.find('[data-testid="app-run-discover-btn"]').trigger('click')
    await flushPromises()

    const sgRows = wrapper.findAll('[data-testid="app-suggestion-row"]')
    expect(sgRows).toHaveLength(1)
    await sgRows[0]!.find('input[type="checkbox"]').setValue(true)
    await wrapper.find('[data-testid="app-apply-suggestions-btn"]').trigger('click')
    await flushPromises()

    expect(saveAssetsSpy).toHaveBeenCalledTimes(1)
    expect(saveAssetsSpy.mock.calls[0]?.[0].items[0]?.asset_key).toBe('srv-1/FacturacionBD/dbo.sp_EmitirFactura')

    // Send footprint to AI Context Builder in 1 click.
    const appStore = useAppStore()
    const basket = useContextBasketStore()
    await wrapper.find('[data-testid="app-send-context-btn"]').trigger('click')
    expect(basket.objectIds).toContain('obj-1')
    expect(appStore.activeTab).toBe('context')

    // Create new application modal.
    await wrapper.find('[data-testid="apps-new-btn"]').trigger('click')
    await wrapper.find('[data-testid="app-form-name"]').setValue('App Camionetas')
    await wrapper.find('[data-testid="app-form-modal"] form').trigger('submit')
    await flushPromises()

    expect(saveAppSpy).toHaveBeenCalledWith(expect.objectContaining({ name: 'App Camionetas' }))
    wrapper.unmount()
  })

  it('switches to Shared Assets & Coverage mode and renders shared assets and unmapped databases', async () => {
    const app1 = makeApp()
    const coverage: ApplicationCoverageReport = {
      total_applications: 2,
      total_mapped_assets: 3,
      shared_assets_count: 1,
      total_user_databases: 2,
      covered_user_databases: 1,
      uncovered_user_databases: 1,
      by_kind: { application: 2 },
      by_environment: { production: 2 },
      by_criticality: { critical: 1, high: 1 },
      by_lifecycle: { active: 2 },
      shared_assets: [
        {
          asset_kind: 'object',
          asset_key: 'srv-1/FacturacionBD/dbo.Facturas',
          display_name: 'dbo.Facturas',
          server_name: 'SQL-PROD-01',
          database_name: 'FacturacionBD',
          resolved: true,
          applications: [
            { id: 'app-1', name: 'Portal Facturación', criticality: 'critical', usage_role: 'read_write' },
            { id: 'app-2', name: 'ERP Contabilidad', criticality: 'high', usage_role: 'read' },
          ],
        },
      ],
      unmapped_databases: [
        {
          server_id: 'srv-1',
          server_name: 'SQL-PROD-01',
          engine: 'mssql',
          database_id: 'db-2',
          database_name: 'LegacyArchivo',
          asset_key: 'srv-1/LegacyArchivo',
        },
      ],
    }

    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      listApplications: vi.fn(async () => [app1]),
      getApplicationDetail: vi.fn(async () => makeDetail(app1)),
      getApplicationCoverageMatrix: vi.fn(async () => coverage),
    })

    const wrapper = mount(ApplicationsView)
    await flushPromises()

    await wrapper.find('[data-testid="apps-mode-coverage"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="app-coverage-panel"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="coverage-shared-item"]')).toHaveLength(1)
    expect(wrapper.findAll('[data-testid="coverage-unmapped-db"]')).toHaveLength(1)
    expect(wrapper.text()).toContain('LegacyArchivo')

    wrapper.unmount()
  })

  it('filters databases in asset picker via mini search, links a DB directly, and browses another DB catalog', async () => {
    const app1 = makeApp()
    const saveAssetsSpy = vi.fn(async (req: SaveApplicationAssetsRequest) =>
      req.items.map((it, idx) => ({
        id: `saved-${idx}`,
        application_id: req.application_id,
        asset_kind: it.asset_kind,
        asset_key: it.asset_key,
        display_name: it.display_name,
        usage_role: it.usage_role,
        notes: it.notes,
        created_at: '2026-12-15T10:00:00Z',
        updated_at: '2026-12-15T10:00:00Z',
      }))
    )

    const sampleServers: ServerView[] = [
      {
        id: 'srv-147',
        name: 'SQL-147',
        engine: 'mssql',
        engine_version: '11.0.3000.0',
        engine_major_version: 11,
        engine_edition: 'Enterprise',
        host: '10.18.18.147',
        port: 1433,
        instance_name: '',
        default_db: 'master',
        auth_mode: 'sql',
        username: 'tejonmap_ro',
        tls_mode: 'true',
        trust_server_cert: true,
        save_password: true,
        has_saved_password: true,
        ro_override_allowed: false,
        last_audit_status: 'green',
        last_audit_json: '',
        last_scanned_at: '2026-12-15T10:00:00Z',
        database_count: 4,
        scanning: false,
      },
    ]
    const sampleDBs = [
      { id: 'db-1', server_id: 'srv-147', name: 'GAO_Tareas', state: 'ONLINE', accessible: true, owner: 'dbo', collation: '', size_mb: 10, metadata_json: '{}', last_seen_at: '' },
      { id: 'db-2', server_id: 'srv-147', name: 'DAVTEUNI', state: 'ONLINE', accessible: true, owner: 'dbo', collation: '', size_mb: 100, metadata_json: '{}', last_seen_at: '' },
      { id: 'db-3', server_id: 'srv-147', name: 'DAVTEUNI_DESA', state: 'ONLINE', accessible: true, owner: 'dbo', collation: '', size_mb: 80, metadata_json: '{}', last_seen_at: '' },
      { id: 'db-4', server_id: 'srv-147', name: 'ContabilidadDB', state: 'ONLINE', accessible: true, owner: 'dbo', collation: '', size_mb: 40, metadata_json: '{}', last_seen_at: '' },
    ]

    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      listApplications: vi.fn(async () => [app1]),
      getApplicationDetail: vi.fn(async () => makeDetail(app1)),
      listServers: vi.fn(async () => sampleServers),
      listServerDatabases: vi.fn(async () => sampleDBs),
      listPrincipals: vi.fn(async () => []),
      listDatabaseCatalog: vi.fn(async (dbId: string) => ({
        database: sampleDBs.find((d) => d.id === dbId) ?? sampleDBs[0]!,
        objects:
          dbId === 'db-3'
            ? [
                {
                  id: 'obj-davte-1',
                  database_id: 'db-3',
                  schema_name: 'dbo',
                  name: 'Equipos',
                  object_type: 'TABLE',
                  parent_object_id: '',
                  row_estimate: 50,
                  description: '',
                  is_encrypted: false,
                  metadata_json: '{}',
                  content_hash: 'h1',
                  last_seen_at: '',
                },
              ]
            : [],
        routines: [],
      })),
      saveApplicationAssets: saveAssetsSpy,
    })

    const serversStore = useServersStore()
    serversStore.servers = sampleServers

    const wrapper = mount(ApplicationsView)
    await flushPromises()

    await wrapper.find('[data-testid="app-link-assets-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="app-asset-picker-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="picker-db-quicklist"]').exists()).toBe(true)

    // Filter 4 DBs down to the 2 DAVTE* DBs
    await wrapper.get('[data-testid="picker-db-search"]').setValue('davte')
    await flushPromises()

    const selectOptions = wrapper.findAll('[data-testid="picker-db-select"] option').map((o) => o.text())
    expect(selectOptions).toContain('DAVTEUNI')
    expect(selectOptions).toContain('DAVTEUNI_DESA')
    expect(selectOptions).not.toContain('GAO_Tareas')
    expect(selectOptions).not.toContain('ContabilidadDB')

    // Link DAVTEUNI directly from quicklist checkbox
    await wrapper.get('[data-testid="picker-db-check-db-2"]').setValue(true)

    // Browse tables/SPs of DAVTEUNI_DESA and select dbo.Equipos
    await wrapper.get('[data-testid="picker-db-browse-db-3"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('dbo.Equipos')
    const tableCheckbox = wrapper
      .findAll('[data-testid="app-asset-picker-modal"] label')
      .find((l) => l.text().includes('dbo.Equipos'))
      ?.find('input[type="checkbox"]')
    expect(tableCheckbox).toBeTruthy()
    await tableCheckbox!.setValue(true)

    await wrapper.get('[data-testid="picker-save-btn"]').trigger('click')
    await flushPromises()

    expect(saveAssetsSpy).toHaveBeenCalledTimes(1)
    const savedItems = saveAssetsSpy.mock.calls[0]?.[0].items ?? []
    expect(savedItems).toHaveLength(2)
    expect(savedItems.map((i) => i.asset_kind).sort()).toEqual(['database', 'object'])

    wrapper.unmount()
  })
})
