import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SmartContextPanel from './components/SmartContextPanel.vue'
import ContextCatalogBrowser from './components/ContextCatalogBrowser.vue'
import ContextBuilderView from './views/ContextBuilderView.vue'
import { useContextBasketStore } from './stores/contextBasket'
import { splitContextIntoParts } from './utils/contextPrompts'
import {
  resetApiOverride,
  setApiOverride,
  type ExportRequest,
  type SmartContextRequest,
  type SmartContextResult,
  type TejonApi,
} from './types/api'
import { createFallbackMockApi } from './types/mockApi'

function buildApi(overrides: Partial<TejonApi> = {}): TejonApi {
  return {
    ...createFallbackMockApi(),
    getAIConfig: vi.fn().mockResolvedValue({
      enabled: false,
      provider_id: 'openai',
      base_url: 'https://api.openai.com/v1',
      model: 'gpt-4o-mini',
      has_api_key: false,
    }),
    listPresets: vi.fn().mockResolvedValue([]),
    previewAIContext: vi.fn().mockImplementation(async (req: ExportRequest) => ({
      content: `# Preview\nrules=${req.domain_rules ?? ''}\ngoal=${req.user_goal ?? ''}`,
      char_count: 60,
      estimated_tokens: 15,
      privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: req.redact_hosts },
    })),
    ...overrides,
  }
}

describe('v2.33.0 Fase 3: Selective SmartContext, Unified Budget, Recipes, Domain Rules, Apps Tab, Searchable DB & Multi-part Copy', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('splitContextIntoParts splits large content at section boundaries with part headers/footers and passes small content through untouched', () => {
    const small = splitContextIntoParts('# Small context', 2000, 'markdown')
    expect(small).toHaveLength(1)
    expect(small[0]!.content).toBe('# Small context')

    const big = [
      '# TejonMap AI Context',
      '## Tables & Views',
      '### dbo.Orders\n' + 'a'.repeat(450),
      '### dbo.Customers\n' + 'b'.repeat(450),
      '### dbo.Invoices\n' + 'c'.repeat(450),
    ].join('\n\n')
    const parts = splitContextIntoParts(big, 700, 'markdown')
    expect(parts.length).toBeGreaterThanOrEqual(2)
    expect(parts[0]!.content).toContain(`[Part 1/${parts.length}`)
    expect(parts[parts.length - 1]!.content).toContain(`[Part ${parts.length}/${parts.length} — Final part`)
  })

  it('SmartContextPanel supports selective checkboxes, unified token budget, and searchable DB selector with status/markers', async () => {
    const suggestSmartContext = vi.fn().mockImplementation(async (req: SmartContextRequest): Promise<SmartContextResult> => ({
      query: req.query,
      server_ids: ['srv-1'],
      database_ids: ['db-1'],
      object_ids: ['obj-1', 'obj-2'],
      routine_ids: ['rt-1'],
      saved_query_ids: [],
      labels: { 'obj-1': 'dbo.Pedidos', 'obj-2': 'dbo.Clientes', 'rt-1': 'dbo.sp_Cierre' },
      items: [
        { kind: 'object', id: 'obj-1', label: 'dbo.Pedidos', server_id: 'srv-1', database_id: 'db-1', database_name: 'PACS', reason: 'bm25_match', score: 10, estimated_tokens: 120 },
        { kind: 'object', id: 'obj-2', label: 'dbo.Clientes', server_id: 'srv-1', database_id: 'db-1', database_name: 'PACS', reason: 'fk_neighbor', score: 8, estimated_tokens: 80 },
        { kind: 'routine', id: 'rt-1', label: 'dbo.sp_Cierre', server_id: 'srv-1', database_id: 'db-1', database_name: 'PACS', reason: 'referencing_routine', score: 7, estimated_tokens: 300 },
      ],
      estimated_tokens: 500,
      token_budget: req.token_budget,
      omitted_count: 0,
    }))
    setApiOverride(
      buildApi({
        listServers: vi.fn().mockResolvedValue([
          { id: 'srv-1', name: 'SQL_MAIN', engine: 'mssql', host: '10.0.0.1', port: 1433 } as never,
        ]),
        listServerDatabases: vi.fn().mockResolvedValue([
          { id: 'db-1', server_id: 'srv-1', name: 'PACS', state: 'ONLINE', accessible: true } as never,
          { id: 'db-2', server_id: 'srv-1', name: 'ArchiveOld', state: 'ONLINE', accessible: true } as never,
        ]),
        listCatalogBookmarks: vi.fn().mockResolvedValue([
          {
            id: 'bm-db1',
            target_kind: 'database',
            target_id: 'db-1',
            server_id: 'srv-1',
            database_id: 'db-1',
            label: 'PACS',
            group_name: '',
            tags: ['marker:critical', 'db_status:active'],
            is_favorite: true,
            recommended_account: '',
            notes: '',
            created_at: '',
            updated_at: '',
          },
        ]),
        suggestSmartContext,
      })
    )

    const basket = useContextBasketStore()
    const wrapper = mount(SmartContextPanel)
    await flushPromises()

    // DB filter narrows options by status term ("activa")
    await wrapper.find('[data-testid="smart-context-db-filter"]').setValue('activa')
    const opts = wrapper.findAll('[data-testid="smart-context-db-select"] option')
    expect(opts.map((o) => o.text()).join(' ')).toContain('PACS')
    expect(opts.map((o) => o.text()).join(' ')).not.toContain('ArchiveOld')

    // Unified budget syncs with basket store
    await wrapper.find('[data-testid="smart-context-budget-select"]').setValue('16000')
    expect(basket.tokenBudgetLimit).toBe(16000)

    await wrapper.find('[data-testid="smart-context-query"]').setValue('pedidos')
    await wrapper.find('[data-testid="smart-context-search-btn"]').trigger('click')
    await flushPromises()

    // Uncheck obj-2 and apply -> emitted result must exclude obj-2
    await wrapper.find('[data-testid="smart-item-check-object-obj-2"]').setValue(false)
    expect(wrapper.find('[data-testid="smart-selected-summary"]').text()).toContain('2/3')

    await wrapper.find('[data-testid="smart-context-replace-btn"]').trigger('click')
    const emitted = wrapper.emitted('apply')
    expect(emitted).toBeTruthy()
    const appliedRes = emitted![0]![0] as SmartContextResult
    expect(appliedRes.object_ids).toEqual(['obj-1'])
    expect(appliedRes.routine_ids).toEqual(['rt-1'])

    // Select none disables buttons
    await wrapper.find('[data-testid="smart-select-all-btn"]').trigger('click')
    await wrapper.find('[data-testid="smart-select-all-btn"]').trigger('click')
    expect((wrapper.find('[data-testid="smart-context-replace-btn"]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it('ContextCatalogBrowser filters DBs with status/markers and adds Application footprint + domain notes from Apps tab', async () => {
    setApiOverride(
      buildApi({
        listServers: vi.fn().mockResolvedValue([
          { id: 'srv-1', name: 'SQL_MAIN', engine: 'mssql', host: '10.0.0.1', port: 1433 } as never,
        ]),
        listServerDatabases: vi.fn().mockResolvedValue([
          { id: 'db-1', server_id: 'srv-1', name: 'PACS', state: 'ONLINE', accessible: true } as never,
          { id: 'db-2', server_id: 'srv-1', name: 'LegacyBackup', state: 'ONLINE', accessible: true } as never,
        ]),
        listDatabaseCatalog: vi.fn().mockResolvedValue({
          database: { id: 'db-1', server_id: 'srv-1', name: 'PACS', state: 'ONLINE', accessible: true } as never,
          objects: [],
          routines: [],
        }),
        listCatalogBookmarks: vi.fn().mockResolvedValue([
          {
            id: 'bm-db1',
            target_kind: 'database',
            target_id: 'db-1',
            server_id: 'srv-1',
            database_id: 'db-1',
            label: 'PACS',
            group_name: '',
            tags: ['marker:critical', 'db_status:active'],
            is_favorite: false,
            recommended_account: '',
            notes: '',
            created_at: '',
            updated_at: '',
          },
        ]),
        listApplications: vi.fn().mockResolvedValue([
          {
            id: 'app-pacs',
            name: 'Capital Humano',
            slug: 'capital-humano',
            kind: 'application',
            environment: 'production',
            criticality: 'high',
            lifecycle: 'active',
            owner: 'RRHH',
            repo_url: '',
            tags: ['asistencia'],
            notes: 'Solo marcajes con estado V son vigentes',
            asset_count: 2,
            created_at: '',
            updated_at: '',
          },
        ]),
        getApplicationDetail: vi.fn().mockResolvedValue({
          application: {
            id: 'app-pacs',
            name: 'Capital Humano',
            slug: 'capital-humano',
            kind: 'application',
            environment: 'production',
            criticality: 'high',
            lifecycle: 'active',
            owner: 'RRHH',
            repo_url: '',
            tags: ['asistencia'],
            notes: 'Solo marcajes con estado V son vigentes',
            asset_count: 2,
            created_at: '',
            updated_at: '',
          },
          assets: [
            { id: 'a1', application_id: 'app-pacs', asset_kind: 'object', asset_key: 'k1', display_name: 'dbo.Marcas', usage_role: 'read_write', notes: '', created_at: '', updated_at: '', resolved: true, object_id: 'obj-marcas' },
            { id: 'a2', application_id: 'app-pacs', asset_kind: 'routine', asset_key: 'k2', display_name: 'dbo.sp_Marcas', usage_role: 'execute', notes: '', created_at: '', updated_at: '', resolved: true, routine_id: 'rt-marcas' },
          ],
          shared_with: [],
        }),
      })
    )

    const basket = useContextBasketStore()
    const wrapper = mount(ContextCatalogBrowser)
    await flushPromises()

    expect(wrapper.find('[data-testid="catalog-selected-db-meta"]').exists()).toBe(true)
    await wrapper.find('[data-testid="catalog-db-filter"]').setValue('pacs')
    expect(wrapper.find('[data-testid="catalog-db-select"]').text()).toContain('PACS')

    await wrapper.find('[data-testid="catalog-tab-apps"]').trigger('click')
    await wrapper.find('[data-testid="catalog-add-app-app-pacs"]').trigger('click')
    await flushPromises()

    expect(basket.objectIds).toContain('obj-marcas')
    expect(basket.routineIds).toContain('rt-marcas')
    expect(basket.domainRules).toContain('Capital Humano: Solo marcajes con estado V son vigentes')
  })

  it('ContextBuilderView applies 1-click recipes, sends domain_rules/user_goal, and renders multi-part copy bar when over budget', async () => {
    const bigContent = '# TejonMap AI Context\n\n### dbo.T1\n' + 'x'.repeat(12000) + '\n\n### dbo.T2\n' + 'y'.repeat(12000)
    const previewAIContext = vi.fn().mockImplementation(async (req: ExportRequest) => ({
      content: bigContent,
      char_count: bigContent.length,
      estimated_tokens: Math.ceil(bigContent.length / 4),
      privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: req.redact_hosts },
    }))
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText, readText: vi.fn().mockResolvedValue('') },
      configurable: true,
    })
    setApiOverride(buildApi({ previewAIContext }))

    const basket = useContextBasketStore()
    basket.tokenBudgetLimit = 4000 // 16000 chars per part -> 24000+ chars splits into 2+ parts
    basket.addObject('o1', 'dbo.T1')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    // 1-click recipe: safe_sql -> mschema + summary + inferred
    await wrapper.find('[data-testid="recipe-safe_sql"]').trigger('click')
    await flushPromises()
    expect(basket.format).toBe('mschema')
    expect(basket.routineMode).toBe('summary')

    // 1-click recipe: security_audit -> markdown + includePermissions
    await wrapper.find('[data-testid="recipe-security_audit"]').trigger('click')
    await flushPromises()
    expect(basket.format).toBe('markdown')
    expect(basket.includePermissions).toBe(true)

    // Goal & Business Rules panel
    await wrapper.find('[data-testid="toggle-goal-rules-btn"]').trigger('click')
    await wrapper.find('[data-testid="context-user-goal-input"]').setValue('Dame un SELECT top 10')
    await wrapper.find('[data-testid="context-domain-rules-input"]').setValue('Estado activo es V')
    await flushPromises()

    expect(previewAIContext).toHaveBeenLastCalledWith(
      expect.objectContaining({
        user_goal: 'Dame un SELECT top 10',
        domain_rules: 'Estado activo es V',
      })
    )

    // Multi-part copy bar is visible and copies Part 1 with framing
    expect(wrapper.find('[data-testid="context-multipart-bar"]').exists()).toBe(true)
    await wrapper.find('[data-testid="copy-part-btn-1"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining('[Part 1/'))
  })
})
