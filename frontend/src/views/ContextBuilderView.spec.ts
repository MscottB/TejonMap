import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ContextBuilderView from './ContextBuilderView.vue'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
  type ExportRequest,
  type SearchResults,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function createMockApi(overrides: Partial<TejonApi> = {}): TejonApi {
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
    getAIConfig: vi.fn().mockResolvedValue({
      enabled: false,
      provider_id: 'openai',
      base_url: 'https://api.openai.com/v1',
      model: 'gpt-4o-mini',
      has_api_key: false,
    }),
    saveAIConfig: vi.fn(),
    exportTeamBundle: vi.fn(),
    previewTeamBundle: vi.fn(),
    importTeamBundle: vi.fn(),
    searchCatalog: vi.fn().mockResolvedValue({
      query: '',
      objects: [],
      columns: [],
      routines: [],
      annotations: [],
    }),
    expandOneHopFK: vi.fn().mockResolvedValue(['obj-orders', 'obj-customers']),
    expandReferencingRoutines: vi.fn().mockResolvedValue(['rt-close-order']),
    buildManualInferencePrompt: vi.fn().mockResolvedValue('PROMPT PARA INFERIR REGLAS'),
    previewAIContext: vi.fn().mockImplementation(async (req: ExportRequest) => {
      const content =
        req.format === 'mermaid'
          ? 'erDiagram\n    dbo_Orders {\n        bigint OrderId PK\n    }'
          : req.format === 'json'
            ? '{"objects":[{"name":"Orders"}]}'
            : '# TejonMap AI Context\n\n### dbo.Orders'
      return {
        content,
        char_count: content.length,
        estimated_tokens: Math.ceil(content.length / 4),
        privacy_summary: {
          row_data_included: false,
          secrets_redacted: true,
          hosts_anonymized: req.redact_hosts,
        },
      }
    }),
    saveAIContextFile: vi.fn().mockResolvedValue('C:/tmp/context.md'),
    listPresets: vi.fn().mockResolvedValue([]),
    savePreset: vi.fn().mockImplementation(async (preset) => ({
      ...preset,
      id: preset.id || 'preset-1',
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    })),
    deletePreset: vi.fn().mockResolvedValue(undefined),
    inferDescriptionsWithAI: vi.fn().mockResolvedValue([
      {
        id: 'ann-ai-1',
        target_kind: 'object',
        target_key: 'dbo.Orders',
        notes: 'Pedidos de clientes',
        source: 'ai_draft',
        revision: 1,
        updated_at: '2026-12-01T00:00:00Z',
      },
    ]),
    eventsOn: vi.fn().mockReturnValue(() => {}),
    ...overrides,
  }
}

describe('Task 11: ContextBuilderView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    vi.useRealTimers()
    resetApiOverride()
  })

  it('displays estimated token counter labeled as approximation and privacy summary "0 filas de datos · 0 contraseñas"', async () => {
    setApiOverride(createMockApi())
    const basket = useContextBasketStore()
    basket.addObject('obj-orders', 'dbo.Orders')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(wrapper.text()).toContain('0 filas de datos · 0 contraseñas')
    const tokenEl = wrapper.find('[data-testid="token-estimate"]')
    expect(tokenEl.exists()).toBe(true)
    expect(tokenEl.text().toLowerCase()).toContain('aprox')
  })

  it('triggers ExpandOneHopFK and ExpandReferencingRoutines on button clicks', async () => {
    const expandOneHopFK = vi.fn().mockResolvedValue(['obj-orders', 'obj-customers'])
    const expandReferencingRoutines = vi.fn().mockResolvedValue(['rt-close-order'])
    setApiOverride(createMockApi({ expandOneHopFK, expandReferencingRoutines }))

    const basket = useContextBasketStore()
    basket.addObject('obj-orders', 'dbo.Orders')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    await wrapper.find('[data-testid="expand-fk-btn"]').trigger('click')
    await flushPromises()
    expect(expandOneHopFK).toHaveBeenCalledWith(['obj-orders'])
    expect(basket.objectIds).toEqual(['obj-orders', 'obj-customers'])

    await wrapper.find('[data-testid="expand-routines-btn"]').trigger('click')
    await flushPromises()
    expect(expandReferencingRoutines).toHaveBeenCalledWith(['obj-orders', 'obj-customers'])
    expect(basket.routineIds).toEqual(['rt-close-order'])
  })

  it('updates preview when switching Markdown / Mermaid / JSON', async () => {
    setApiOverride(createMockApi())
    const basket = useContextBasketStore()
    basket.addObject('obj-orders', 'dbo.Orders')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(wrapper.find('[data-testid="context-preview-code"]').text()).toContain('# TejonMap AI Context')

    await wrapper.find('[data-testid="format-select"]').setValue('mermaid')
    await flushPromises()
    expect(wrapper.find('[data-testid="context-preview-code"]').text()).toContain('erDiagram')

    await wrapper.find('[data-testid="format-select"]').setValue('json')
    await flushPromises()
    expect(wrapper.find('[data-testid="context-preview-code"]').text()).toContain('"objects"')
  })

  it('enables "Inferir descripciones con IA" only when AI config is enabled', async () => {
    setApiOverride(
      createMockApi({
        getAIConfig: vi.fn().mockResolvedValue({
          enabled: false,
          provider_id: 'openai',
          base_url: 'https://api.openai.com/v1',
          model: 'gpt-4o-mini',
          has_api_key: false,
        }),
      })
    )

    const wrapperDisabled = mount(ContextBuilderView)
    await flushPromises()

    const btnDisabled = wrapperDisabled.find('[data-testid="infer-ai-btn"]')
    expect(btnDisabled.exists()).toBe(true)
    expect((btnDisabled.element as HTMLButtonElement).disabled).toBe(true)

    const inferDescriptionsWithAI = vi.fn().mockResolvedValue([
      {
        id: 'ann-1',
        target_kind: 'object',
        target_key: 'dbo.Orders',
        notes: 'Pedidos',
        source: 'ai_draft',
        revision: 1,
        updated_at: '2026-12-01T00:00:00Z',
      },
    ])
    setApiOverride(
      createMockApi({
        getAIConfig: vi.fn().mockResolvedValue({
          enabled: true,
          provider_id: 'openai',
          base_url: 'https://api.openai.com/v1',
          model: 'gpt-4o-mini',
          has_api_key: true,
        }),
        inferDescriptionsWithAI,
      })
    )

    const wrapperEnabled = mount(ContextBuilderView)
    await flushPromises()

    const btnEnabled = wrapperEnabled.find('[data-testid="infer-ai-btn"]')
    expect((btnEnabled.element as HTMLButtonElement).disabled).toBe(false)
    await btnEnabled.trigger('click')
    await flushPromises()

    expect(inferDescriptionsWithAI).toHaveBeenCalledTimes(1)
    expect(wrapperEnabled.text()).toContain('1 borrador')
  })

  it('builds manual inference prompt without API and saves/loads presets', async () => {
    const buildManualInferencePrompt = vi.fn().mockResolvedValue('PROMPT PARA INFERIR REGLAS')
    const savePreset = vi.fn().mockResolvedValue({
      id: 'preset-1',
      name: 'Core Orders',
      description: '',
      selection_json: '{"server_ids":[],"database_ids":[],"object_ids":["obj-orders"],"routine_ids":[],"link_ids":[],"include_permissions":false}',
      format: 'markdown',
      redact_hosts: true,
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    })
    setApiOverride(createMockApi({ buildManualInferencePrompt, savePreset }))

    const basket = useContextBasketStore()
    basket.addObject('obj-orders', 'dbo.Orders')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    await wrapper.find('[data-testid="copy-inference-prompt-btn"]').trigger('click')
    await flushPromises()
    expect(buildManualInferencePrompt).toHaveBeenCalledTimes(1)

    await wrapper.find('[data-testid="preset-name-input"]').setValue('Core Orders')
    await wrapper.find('[data-testid="save-preset-btn"]').trigger('click')
    await flushPromises()
    expect(savePreset).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Core Orders',
        format: 'markdown',
        redact_hosts: true,
      })
    )
    expect(wrapper.text()).toContain('Core Orders')
  })

  it('refreshes AI config when AISettingsModal closes and handles corrupt preset JSON safely', async () => {
    const getAIConfig = vi
      .fn()
      .mockResolvedValueOnce({
        enabled: false,
        provider_id: 'openai',
        base_url: 'https://api.openai.com/v1',
        model: 'gpt-4o-mini',
        has_api_key: false,
      })
      .mockResolvedValueOnce({
        enabled: true,
        provider_id: 'openai',
        base_url: 'https://api.openai.com/v1',
        model: 'gpt-4o-mini',
        has_api_key: true,
      })
    setApiOverride(createMockApi({ getAIConfig }))

    const appStore = useAppStore()
    const basket = useContextBasketStore()
    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect((wrapper.find('[data-testid="infer-ai-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    appStore.showAISettingsModal = true
    await flushPromises()
    appStore.showAISettingsModal = false
    await flushPromises()

    expect(getAIConfig).toHaveBeenCalledTimes(2)
    expect((wrapper.find('[data-testid="infer-ai-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    const ok = basket.applyPreset({
      id: 'bad',
      name: 'Corrupt',
      description: '',
      selection_json: '{bad-json',
      format: 'markdown',
      redact_hosts: true,
      created_at: '',
      updated_at: '',
    })
    expect(ok).toBe(false)
  })

  it('keeps 60s clipboard auto-clear timer alive after navigating away from ContextBuilderView', async () => {
    vi.useFakeTimers()
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    setApiOverride(createMockApi())
    const basket = useContextBasketStore()
    basket.addObject('obj-orders', 'dbo.Orders')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    await wrapper.find('[data-testid="copy-context-btn"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining('dbo.Orders'))

    // Simulate navigating to another tab (unmounting ContextBuilderView).
    wrapper.unmount()

    await vi.advanceTimersByTimeAsync(60_000)
    expect(writeText).toHaveBeenLastCalledWith('')
    basket.clearClipboardTimer()
  })

  it('awaits latest preview after toggling redactHosts before copying context or inference prompt', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    const previewAIContext = vi.fn().mockImplementation(async (req: ExportRequest) => {
      const content = req.redact_hosts ? 'HOST_01' : '10.0.0.10'
      return {
        content,
        char_count: content.length,
        estimated_tokens: 3,
        privacy_summary: {
          row_data_included: false,
          secrets_redacted: true,
          hosts_anonymized: req.redact_hosts,
        },
      }
    })
    const buildManualInferencePrompt = vi
      .fn()
      .mockImplementation(async (req: ExportRequest) => (req.redact_hosts ? 'PROMPT:HOST_01' : 'PROMPT:10.0.0.10'))
    setApiOverride(createMockApi({ previewAIContext, buildManualInferencePrompt }))

    const basket = useContextBasketStore()
    basket.addObject('obj-orders', 'dbo.Orders')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(wrapper.find('[data-testid="context-preview-code"]').text()).toBe('HOST_01')

    // Toggle redactHosts off and immediately click copy without waiting for watcher flush.
    const toggle = wrapper.find('[data-testid="redact-hosts-toggle"]')
    await toggle.setValue(false)
    await wrapper.find('[data-testid="copy-context-btn"]').trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith('10.0.0.10')

    await toggle.setValue(true)
    await wrapper.find('[data-testid="copy-inference-prompt-btn"]').trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenLastCalledWith('PROMPT:HOST_01')
    basket.clearClipboardTimer()
  })

  it('ignores stale quick search responses in ContextBuilderView', async () => {
    let resolveSlow!: (val: SearchResults) => void
    let resolveFast!: (val: SearchResults) => void
    const searchCatalog = vi
      .fn()
      .mockReturnValueOnce(new Promise((r) => { resolveSlow = r }))
      .mockReturnValueOnce(new Promise((r) => { resolveFast = r }))

    setApiOverride(createMockApi({ searchCatalog }))
    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    const input = wrapper.find('[data-testid="basket-quick-search"]')
    await input.setValue('stale')
    await input.trigger('keyup.enter')
    await input.setValue('fresh')
    await input.trigger('keyup.enter')

    resolveFast({
      query: 'fresh',
      objects: [{
        id: 'obj-fresh',
        database_id: 'db-1',
        database_name: 'CoreERP',
        server_id: 'srv-1',
        server_name: 'Prod',
        schema_name: 'dbo',
        name: 'FreshTable',
        object_type: 'TABLE',
        parent_object_id: '',
        row_estimate: 10,
        description: '',
        is_encrypted: false,
        metadata_json: '',
        content_hash: '',
        last_seen_at: '',
      }],
      columns: [],
      routines: [],
      annotations: [],
    })
    await flushPromises()
    expect(wrapper.text()).toContain('FreshTable')

    resolveSlow({
      query: 'stale',
      objects: [{
        id: 'obj-stale',
        database_id: 'db-1',
        database_name: 'CoreERP',
        server_id: 'srv-1',
        server_name: 'Prod',
        schema_name: 'dbo',
        name: 'StaleTable',
        object_type: 'TABLE',
        parent_object_id: '',
        row_estimate: 10,
        description: '',
        is_encrypted: false,
        metadata_json: '',
        content_hash: '',
        last_seen_at: '',
      }],
      columns: [],
      routines: [],
      annotations: [],
    })
    await flushPromises()
    expect(wrapper.text()).toContain('FreshTable')
    expect(wrapper.text()).not.toContain('StaleTable')
  })

  it('renders and removes chips for serverIds, databaseIds, and linkIds alongside objectIds and routineIds', async () => {
    setApiOverride(createMockApi())
    const basket = useContextBasketStore()
    basket.addServers(['srv-1'], { 'srv-1': 'Prod SQL 01' })
    basket.addDatabases(['db-1'], { 'db-1': 'CoreERP' })
    basket.addObject('obj-orders', 'dbo.Orders')
    basket.addRoutine('rt-1', 'sp_CloseOrder')
    basket.addLinks(['lnk-1'], { 'lnk-1': 'LEGACY_LINK' })

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(wrapper.find('[data-testid="basket-chips-servers"]').text()).toContain('Prod SQL 01')
    expect(wrapper.find('[data-testid="basket-chips-databases"]').text()).toContain('CoreERP')
    expect(wrapper.find('[data-testid="basket-chips-objects"]').text()).toContain('dbo.Orders')
    expect(wrapper.find('[data-testid="basket-chips-routines"]').text()).toContain('sp_CloseOrder')
    expect(wrapper.find('[data-testid="basket-chips-links"]').text()).toContain('LEGACY_LINK')

    await wrapper.find('[data-testid="remove-server-srv-1"]').trigger('click')
    await wrapper.find('[data-testid="remove-database-db-1"]').trigger('click')
    await wrapper.find('[data-testid="remove-link-lnk-1"]').trigger('click')
    await flushPromises()

    expect(basket.serverIds).toEqual([])
    expect(basket.databaseIds).toEqual([])
    expect(basket.linkIds).toEqual([])
    expect(basket.objectIds).toEqual(['obj-orders'])
    expect(basket.routineIds).toEqual(['rt-1'])
  })

  it('browses server/db catalog, adds whole DB in one click, applies prompt template, and opens AI settings shortcut', async () => {
    const listServers = vi.fn().mockResolvedValue([
      { id: 'srv-1', name: 'Prod PG', engine: 'postgres', last_audit_status: 'green' },
    ])
    const listServerDatabases = vi.fn().mockResolvedValue([
      { id: 'db-sales', server_id: 'srv-1', name: 'sales', state: 'ONLINE', accessible: true },
    ])
    const listDatabaseCatalog = vi.fn().mockResolvedValue({
      database: { id: 'db-sales', server_id: 'srv-1', name: 'sales', state: 'ONLINE', accessible: true },
      objects: [
        { id: 'obj-1', database_id: 'db-sales', schema_name: 'public', name: 'orders', object_type: 'table' },
      ],
      routines: [
        { id: 'rt-1', database_id: 'db-sales', schema_name: 'public', name: 'sp_close', routine_type: 'procedure' },
      ],
    })

    setApiOverride(
      createMockApi({
        listServers,
        listServerDatabases,
        listDatabaseCatalog,
      })
    )

    const appStore = useAppStore()
    const basket = useContextBasketStore()
    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    // Empty state onboarding guide visible initially
    expect(wrapper.find('[data-testid="context-empty-guide"]').exists()).toBe(true)

    // One-click "+ Toda la BD" populates db, objects, and routines
    await wrapper.find('[data-testid="catalog-add-all-db"]').trigger('click')
    await flushPromises()

    expect(basket.databaseIds).toEqual(['db-sales'])
    expect(basket.objectIds).toEqual(['obj-1'])
    expect(basket.routineIds).toEqual(['rt-1'])
    expect(wrapper.find('[data-testid="context-empty-guide"]').exists()).toBe(false)

    // Selecting a prompt template wraps preview cleanly
    await wrapper.find('[data-testid="prompt-template-select"]').setValue('explain_arch')
    await flushPromises()
    expect(wrapper.find('[data-testid="context-preview-code"]').text()).toContain('arquitecto de datos')
    expect(wrapper.find('[data-testid="token-budget-bar"]').exists()).toBe(true)

    // Shortcut opens AI Settings modal when BYOK is disabled
    await wrapper.find('[data-testid="open-ai-settings-shortcut"]').trigger('click')
    expect(appStore.showAISettingsModal).toBe(true)
  })

  it('suggests Smart Context via FTS5 Graph-RAG and populates objects, routines, and saved queries in basket', async () => {
    const suggestSmartContext = vi.fn().mockResolvedValue({
      query: 'cobros tickets',
      server_ids: [],
      database_ids: [],
      object_ids: ['obj-tickets', 'obj-tarifas'],
      routine_ids: ['rt-cierre'],
      saved_query_ids: ['sq-tickets'],
      labels: {
        'obj-tickets': 'dbo.Tickets',
        'obj-tarifas': 'dbo.Tarifas',
        'rt-cierre': 'dbo.sp_CerrarTicket',
        'sq-tickets': 'Tickets vigentes',
      },
      items: [
        {
          kind: 'object',
          id: 'obj-tickets',
          label: 'dbo.Tickets',
          server_id: 'srv-1',
          database_id: 'db-1',
          database_name: 'Parking',
          reason: 'bm25_match',
          score: 10,
          estimated_tokens: 180,
        },
        {
          kind: 'object',
          id: 'obj-tarifas',
          label: 'dbo.Tarifas',
          server_id: 'srv-1',
          database_id: 'db-1',
          database_name: 'Parking',
          reason: 'fk_neighbor',
          score: 6,
          estimated_tokens: 140,
        },
        {
          kind: 'saved_query',
          id: 'sq-tickets',
          label: 'Tickets vigentes',
          server_id: 'srv-1',
          database_id: 'db-1',
          database_name: 'Parking',
          reason: 'saved_query',
          score: 5,
          estimated_tokens: 90,
        },
      ],
      estimated_tokens: 410,
      token_budget: 8000,
      omitted_count: 0,
    })

    setApiOverride(createMockApi({ suggestSmartContext }))
    const basket = useContextBasketStore()
    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    await wrapper.find('[data-testid="smart-context-query"]').setValue('cobros tickets')
    await wrapper.find('[data-testid="smart-context-search-btn"]').trigger('click')
    await flushPromises()

    expect(suggestSmartContext).toHaveBeenCalledWith(
      expect.objectContaining({
        query: 'cobros tickets',
        token_budget: 8000,
      })
    )
    expect(wrapper.find('[data-testid="smart-context-panel"]').text()).toContain('dbo.Tickets')
    expect(wrapper.find('[data-testid="smart-context-panel"]').text()).toContain('FK 1-salto')

    await wrapper.find('[data-testid="smart-context-replace-btn"]').trigger('click')
    await flushPromises()

    expect(basket.objectIds).toEqual(['obj-tickets', 'obj-tarifas'])
    expect(basket.routineIds).toEqual(['rt-cierre'])
    expect(basket.savedQueryIds).toEqual(['sq-tickets'])
    expect(wrapper.find('[data-testid="basket-chips-queries"]').text()).toContain('Tickets vigentes')
  })
})
