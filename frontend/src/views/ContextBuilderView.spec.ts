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

  it('displays estimated token counter labeled as approximation and privacy summary "0 filas de datos · patrones de secretos conocidos ocultos"', async () => {
    setApiOverride(createMockApi())
    const basket = useContextBasketStore()
    basket.addObject('obj-orders', 'dbo.Orders')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(wrapper.text()).toContain('0 filas de datos · patrones de secretos conocidos ocultos')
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

  it('keeps 60s conditional clipboard auto-clear alive across unmounts and skips clearing if user changed clipboard', async () => {
    vi.useFakeTimers()
    let currentClip = ''
    const ClipboardSetText = vi.fn().mockImplementation(async (val: string) => {
      currentClip = val
      return true
    })
    const ClipboardGetText = vi.fn().mockImplementation(async () => currentClip)
    ;(window as unknown as { runtime?: { ClipboardSetText?: typeof ClipboardSetText; ClipboardGetText?: typeof ClipboardGetText } }).runtime = {
      ClipboardSetText,
      ClipboardGetText,
    }

    try {
      setApiOverride(createMockApi())
      const basket = useContextBasketStore()
      basket.addObject('obj-orders', 'dbo.Orders')

      const wrapper = mount(ContextBuilderView)
      await flushPromises()

      await wrapper.find('[data-testid="copy-context-btn"]').trigger('click')
      await flushPromises()
      expect(ClipboardSetText).toHaveBeenCalledWith(expect.stringContaining('dbo.Orders'))
      expect(currentClip).toContain('dbo.Orders')

      // Simulate navigating to another tab (unmounting ContextBuilderView).
      wrapper.unmount()

      // First scenario: clipboard untouched -> cleared after 60s.
      await vi.advanceTimersByTimeAsync(60_000)
      expect(ClipboardSetText).toHaveBeenLastCalledWith('')
      expect(currentClip).toBe('')

      // Second scenario: user copied something else during 60s window -> auto-clear must NOT overwrite it.
      const wrapper2 = mount(ContextBuilderView)
      await flushPromises()
      await wrapper2.find('[data-testid="copy-context-btn"]').trigger('click')
      await flushPromises()
      currentClip = 'user copied new SQL snippet'
      await vi.advanceTimersByTimeAsync(60_000)
      expect(currentClip).toBe('user copied new SQL snippet')
      basket.clearClipboardTimer()
    } finally {
      delete (window as unknown as { runtime?: unknown }).runtime
      vi.useRealTimers()
    }
  })

  it('aborts AI inference if preview refresh fails, shows unknown privacy bar on error, and passes prompt_prefix when saving file', async () => {
    const previewAIContext = vi
      .fn()
      .mockResolvedValueOnce({
        content: 'HOST_01 schema',
        char_count: 14,
        estimated_tokens: 4,
        privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: true },
      })
      .mockRejectedValueOnce(new Error('Preview build failed'))
    const inferDescriptionsWithAI = vi.fn().mockResolvedValue([])
    const saveAIContextFile = vi.fn().mockResolvedValue('C:/exports/ctx.md')
    setApiOverride(createMockApi({ previewAIContext, inferDescriptionsWithAI, saveAIContextFile }))

    const basket = useContextBasketStore()
    basket.addObject('obj-orders', 'dbo.Orders')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    // Select a non-pure template and Save File -> passes prompt_prefix
    await wrapper.find('[data-testid="prompt-template-select"]').setValue('safe_sql')
    await flushPromises()
    await wrapper.find('[data-testid="save-context-file-btn"]').trigger('click')
    await flushPromises()
    expect(saveAIContextFile).toHaveBeenCalledWith(
      expect.objectContaining({
        prompt_prefix: expect.stringContaining('SELECT'),
      })
    )

    // Toggle redactHosts so preview signature changes -> next preview fails -> privacy bar shows desconocido & AI inference aborts
    await wrapper.find('[data-testid="redact-hosts-toggle"]').setValue(false)
    await flushPromises()
    expect(wrapper.find('[data-testid="privacy-summary-bar"]').text().toLowerCase()).toContain('desconocido')

    await wrapper.find('[data-testid="infer-ai-btn"]').trigger('click')
    await flushPromises()
    expect(inferDescriptionsWithAI).not.toHaveBeenCalled()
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

  it('requires confirmation before deleting a saved preset and shows target AI host warning when unredacted', async () => {
    const deletePreset = vi.fn().mockResolvedValue(undefined)
    setApiOverride(
      createMockApi({
        getAIConfig: vi.fn().mockResolvedValue({
          enabled: true,
          provider_id: 'openai',
          base_url: 'https://api.example-ai.com/v1',
          model: 'gpt-4o-mini',
          timeout_seconds: 120,
          response_language: 'es',
          has_api_key: true,
          saved_key_providers: ['openai'],
        }),
        listPresets: vi.fn().mockResolvedValue([
          {
            id: 'preset-1',
            name: 'Billing Core',
            description: '',
            selection_json: '{}',
            format: 'markdown',
            redact_hosts: true,
            created_at: '',
            updated_at: '',
          },
        ]),
        deletePreset,
      })
    )

    const basket = useContextBasketStore()
    basket.redactHosts = false

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(wrapper.find('[data-testid="context-ai-host-notice"]').text()).toContain('api.example-ai.com')
    await wrapper.find('[data-testid="delete-preset-preset-1"]').trigger('click')
    await flushPromises()

    expect(deletePreset).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="delete-preset-confirm-modal"]').exists()).toBe(true)
    await wrapper.find('[data-testid="confirm-delete-preset-btn"]').trigger('click')
    await flushPromises()
    expect(deletePreset).toHaveBeenCalledWith('preset-1')
  })

  it('unlocks SmartContextPanel and ContextCatalogBrowser on in-flight invalidation and preserves selectedDatabaseId on catalogVersion reload', async () => {
    let resolveSmart!: (res: Awaited<ReturnType<NonNullable<TejonApi['suggestSmartContext']>>>) => void
    const suggestSmartContext = vi
      .fn()
      .mockImplementationOnce(
        () => new Promise((r) => {
          resolveSmart = r
        })
      )
      .mockResolvedValueOnce({
        query: 'second query',
        server_ids: ['srv-1'],
        database_ids: ['db-1'],
        object_ids: ['obj-new'],
        routine_ids: [],
        saved_query_ids: [],
        items: [],
        labels: {},
        estimated_tokens: 10,
        token_budget: 8000,
        omitted_count: 0,
      })

    let resolveCatalogSlow!: (res: Awaited<ReturnType<NonNullable<TejonApi['listDatabaseCatalog']>>>) => void
    const listDatabaseCatalog = vi
      .fn()
      .mockImplementation((dbId: string) => {
        if (dbId === 'db-1') {
          return new Promise((r) => {
            resolveCatalogSlow = r
          })
        }
        return Promise.resolve({
          database: { id: dbId, server_id: 'srv-1', name: dbId === 'db-2' ? 'BillingDB' : 'CoreDB', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 10, metadata_json: '{}', last_seen_at: '' },
          objects: [{ id: `obj-${dbId}`, database_id: dbId, schema_name: 'dbo', name: 'T1', object_type: 'table', parent_object_id: '', row_estimate: 1, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '' }],
          routines: [],
        })
      })

    const { useServersStore } = await import('../stores/servers')
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([
          {
            id: 'srv-1',
            name: 'Prod',
            engine: 'mssql',
            engine_version: '16.0',
            engine_major_version: 16,
            engine_edition: 'Standard',
            host: '10.0.0.10',
            port: 1433,
            instance_name: '',
            default_db: 'CoreDB',
            auth_mode: 'sql',
            username: 'ro',
            tls_mode: 'true',
            trust_server_cert: false,
            save_password: true,
            has_saved_password: true,
            ro_override_allowed: false,
            last_audit_status: 'green',
            last_audit_json: '',
            last_scanned_at: '',
            database_count: 2,
            scanning: false,
          },
          {
            id: 'srv-2',
            name: 'EmptySrv',
            engine: 'postgres',
            engine_version: '16.0',
            engine_major_version: 16,
            engine_edition: '',
            host: '10.0.0.20',
            port: 5432,
            instance_name: '',
            default_db: 'postgres',
            auth_mode: 'sql',
            username: 'ro',
            tls_mode: 'true',
            trust_server_cert: false,
            save_password: true,
            has_saved_password: true,
            ro_override_allowed: false,
            last_audit_status: 'green',
            last_audit_json: '',
            last_scanned_at: '',
            database_count: 0,
            scanning: false,
          },
        ]),
        listServerDatabases: vi.fn().mockImplementation(async (srvId: string) =>
          srvId === 'srv-1'
            ? [
                { id: 'db-1', server_id: 'srv-1', name: 'CoreDB', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 10, metadata_json: '{}', last_seen_at: '' },
                { id: 'db-2', server_id: 'srv-1', name: 'BillingDB', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 20, metadata_json: '{}', last_seen_at: '' },
              ]
            : []
        ),
        listDatabaseCatalog,
        suggestSmartContext,
      })
    )

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    // Catalog browser started loading db-1; switch to srv-2 before db-1 settles
    expect(wrapper.find('[data-testid="catalog-db-select"]').exists()).toBe(true)
    await wrapper.find('[data-testid="catalog-server-select"]').setValue('srv-2')
    await flushPromises()
    resolveCatalogSlow({
      database: { id: 'db-1', server_id: 'srv-1', name: 'CoreDB', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 10, metadata_json: '{}', last_seen_at: '' },
      objects: [{ id: 'obj-stale', database_id: 'db-1', schema_name: 'dbo', name: 'StaleTbl', object_type: 'table', parent_object_id: '', row_estimate: 1, description: '', is_encrypted: false, metadata_json: '{}', content_hash: '', last_seen_at: '' }],
      routines: [],
    })
    await flushPromises()
    expect(wrapper.text()).not.toContain('StaleTbl')

    // Select srv-1 -> db-2, then bump catalogVersion and ensure db-2 stays selected
    await wrapper.find('[data-testid="catalog-server-select"]').setValue('srv-1')
    await flushPromises()
    await wrapper.find('[data-testid="catalog-db-select"]').setValue('db-2')
    await flushPromises()
    const serversStore = useServersStore()
    serversStore.bumpCatalogVersion()
    await flushPromises()
    expect((wrapper.find('[data-testid="catalog-db-select"]').element as HTMLSelectElement).value).toBe('db-2')

    // SmartContextPanel: typing while searching resets button disabled state & drops stale result
    await wrapper.find('[data-testid="smart-context-query"]').setValue('first query')
    await wrapper.find('[data-testid="smart-context-search-btn"]').trigger('click')
    expect((wrapper.find('[data-testid="smart-context-search-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    await wrapper.find('[data-testid="smart-context-query"]').setValue('second query')
    await flushPromises()
    expect((wrapper.find('[data-testid="smart-context-search-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    resolveSmart({
      query: 'first query',
      server_ids: ['srv-1'],
      database_ids: ['db-1'],
      object_ids: ['obj-stale-smart'],
      routine_ids: [],
      saved_query_ids: [],
      items: [{ kind: 'object', id: 'obj-stale-smart', label: 'dbo.StaleSmart', server_id: 'srv-1', database_id: 'db-1', database_name: 'CoreDB', reason: 'match', score: 1, estimated_tokens: 5 }],
      labels: {},
      estimated_tokens: 5,
      token_budget: 8000,
      omitted_count: 0,
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="smart-context-panel"]').text()).not.toContain('dbo.StaleSmart')

    await wrapper.find('[data-testid="smart-context-search-btn"]').trigger('click')
    await flushPromises()
    expect(suggestSmartContext).toHaveBeenCalledTimes(2)
  })

  it('browses saved RO queries & Logbook bookmarks, adds critical/important items in one click, and shortcuts to Logbook/Queries', async () => {
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([
          { id: 'srv-1', name: 'ProdSQL', engine: 'mssql', last_audit_status: 'green' },
        ]),
        listServerDatabases: vi.fn().mockResolvedValue([
          { id: 'db-master', server_id: 'srv-1', name: 'master', state: 'ONLINE', accessible: true },
          { id: 'db-erp', server_id: 'srv-1', name: 'CoreERP', state: 'ONLINE', accessible: true },
        ]),
        listDatabaseCatalog: vi.fn().mockResolvedValue({
          database: { id: 'db-erp', server_id: 'srv-1', name: 'CoreERP', state: 'ONLINE', accessible: true },
          objects: [
            { id: 'obj-orders', database_id: 'db-erp', schema_name: 'dbo', name: 'Orders', object_type: 'table', parent_object_id: '' },
          ],
          routines: [],
        }),
        listSavedQueries: vi.fn().mockResolvedValue([
          {
            id: 'sq-10',
            server_id: 'srv-1',
            database_id: 'db-erp',
            database_name: 'CoreERP',
            title: 'Cierre Diario RO',
            description: '',
            sql_text: 'SELECT 1',
            group_name: '',
            tags: [],
            is_favorite: true,
            related_routine_id: '',
            recommended_account: '',
            created_at: '',
            updated_at: '',
          },
        ]),
        listCatalogBookmarks: vi.fn().mockResolvedValue([
          {
            id: 'bm-crit',
            target_kind: 'object',
            target_id: 'obj-orders',
            server_id: 'srv-1',
            database_id: 'db-erp',
            label: 'dbo.Orders',
            group_name: 'Core',
            tags: ['marker:critical'],
            is_favorite: true,
            recommended_account: '',
            notes: '',
            created_at: '',
            updated_at: '',
          },
        ]),
      })
    )

    const appStore = useAppStore()
    const basket = useContextBasketStore()
    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    // User DB 'CoreERP' auto-selected ahead of system DB 'master'
    expect((wrapper.find('[data-testid="catalog-db-select"]').element as HTMLSelectElement).value).toBe('db-erp')

    // Add critical/important bookmarks in one click
    await wrapper.find('[data-testid="catalog-add-important-btn"]').trigger('click')
    expect(basket.objectIds).toContain('obj-orders')

    // Switch to Queries tab and toggle saved query into basket
    await wrapper.find('[data-testid="catalog-tab-queries"]').trigger('click')
    await wrapper.find('[data-testid="catalog-sq-sq-10"]').trigger('click')
    expect(basket.savedQueryIds).toEqual(['sq-10'])

    // Bookmarks tab shows marker badge
    await wrapper.find('[data-testid="catalog-tab-bookmarks"]').trigger('click')
    expect(wrapper.find('[data-testid="catalog-bm-obj-orders"]').text()).toContain('Crítico')

    // Knowledge strip shortcuts jump to Logbook / Queries
    await wrapper.find('[data-testid="context-open-logbook-btn"]').trigger('click')
    expect(appStore.activeTab).toBe('logbook')
  })

  it('enforces enterprise_policy enforce_host_redaction even after preset application', async () => {
    setApiOverride(
      createMockApi({
        listPresets: vi.fn().mockResolvedValue([
          {
            id: 'preset-unredacted',
            name: 'Unredacted Preset',
            description: '',
            selection_json: '{}',
            format: 'markdown',
            redact_hosts: false,
            created_at: '',
            updated_at: '',
          },
        ]),
      })
    )

    const appStore = useAppStore()
    const basket = useContextBasketStore()
    basket.redactHosts = false
    appStore.status = {
      ...appStore.status,
      enterprise_policy: {
        active: true,
        source: 'registry',
        organization_name: 'Acme Corp',
        block_amber_override: false,
        disable_adhoc_queries: false,
        require_ticket_for_amber: false,
        require_tls_strict: false,
        disable_remote_ai: false,
        enforce_host_redaction: true,
      },
    }

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(wrapper.find('[data-testid="context-redaction-policy-banner"]').exists()).toBe(true)
    const toggle = wrapper.find('[data-testid="redact-hosts-toggle"]').element as HTMLInputElement
    expect(toggle.checked).toBe(true)
    expect(toggle.disabled).toBe(true)
    expect(basket.redactHosts).toBe(true)

    // Applying a preset that stored redact_hosts=false must still keep redactHosts=true & disabled
    await wrapper.find('[data-testid="apply-preset-preset-unredacted"]').trigger('click')
    await flushPromises()
    expect(basket.redactHosts).toBe(true)
    expect(toggle.checked).toBe(true)
    expect(toggle.disabled).toBe(true)
  })

  it('filters the catalog by schema or qualified name, bulk-adds/removes only the listed rows and caps rendered rows', async () => {
    const objects = Array.from({ length: 450 }, (_, i) => ({
      id: `obj-${i}`,
      database_id: 'db-1',
      schema_name: i < 30 ? 'ventas' : 'dbo',
      name: `T${i}`,
      object_type: 'table',
      parent_object_id: '',
    }))
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([{ id: 'srv-1', name: 'Prod', engine: 'mssql' }]),
        listServerDatabases: vi.fn().mockResolvedValue([{ id: 'db-1', server_id: 'srv-1', name: 'ERP' }]),
        listDatabaseCatalog: vi.fn().mockResolvedValue({
          database: { id: 'db-1', server_id: 'srv-1', name: 'ERP' },
          objects,
          routines: [],
        }),
      })
    )
    const basket = useContextBasketStore()
    const wrapper = mount(ContextBuilderView)
    await flushPromises()
    const rows = () => wrapper.findAll('[data-testid^="catalog-obj-"]')

    expect(rows()).toHaveLength(200)
    await wrapper.find('[data-testid="catalog-show-more"]').trigger('click')
    expect(rows()).toHaveLength(400)

    await wrapper.find('[data-testid="catalog-schema-filter"]').setValue('ventas')
    expect(rows()).toHaveLength(30)
    await wrapper.find('[data-testid="catalog-add-filtered"]').trigger('click')
    expect(basket.objectIds).toHaveLength(30)
    expect(basket.labelFor('obj-0')).toBe('ventas.T0')
    expect(wrapper.find('[data-testid="context-status-notice"]').text()).toContain('30')

    // "ventas.t1" matches T1 and T10..T19 through the qualified name.
    await wrapper.find('[data-testid="catalog-filter-input"]').setValue('ventas.t1')
    expect(rows()).toHaveLength(11)
    await wrapper.find('[data-testid="catalog-remove-filtered"]').trigger('click')
    expect(basket.objectIds).toHaveLength(19)

    await wrapper.find('[data-testid="catalog-filter-input"]').setValue('no-such-table')
    expect(wrapper.find('[data-testid="catalog-list-empty"]').exists()).toBe(true)
  })

  it('sizes the text that Copy sends (template included), warns over budget, trims a huge preview and blocks copying an empty basket', async () => {
    const content = 'x'.repeat(32000)
    setApiOverride(
      createMockApi({
        previewAIContext: vi.fn().mockResolvedValue({
          content,
          char_count: content.length,
          estimated_tokens: 1,
          privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: true },
        }),
      })
    )
    const basket = useContextBasketStore()
    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    const copyBtn = wrapper.find('[data-testid="copy-context-btn"]').element as HTMLButtonElement
    expect(copyBtn.disabled).toBe(true)
    expect(wrapper.find('[data-testid="context-summary"]').text()).toContain('Sugerir IA')

    basket.addObject('obj-orders', 'dbo.Orders')
    await flushPromises()
    expect(copyBtn.disabled).toBe(false)
    expect(wrapper.find('[data-testid="context-summary"]').text()).toContain('Tablas / Vistas (1)')

    // 32000 chars is exactly 8000 tokens: at the 8k budget, not over it.
    await wrapper.find('[data-testid="token-budget-select"]').setValue('8000')
    expect(wrapper.find('[data-testid="context-over-budget"]').exists()).toBe(false)
    await wrapper.find('[data-testid="prompt-template-select"]').setValue('safe_sql')
    expect(wrapper.find('[data-testid="context-over-budget"]').exists()).toBe(true)

    expect(wrapper.find('[data-testid="context-preview-truncated"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="context-preview-code"]').text()).toHaveLength(20000)
    await wrapper.find('[data-testid="context-preview-truncated"] button').trigger('click')
    expect(wrapper.find('[data-testid="context-preview-code"]').text().length).toBeGreaterThan(32000)
  })

  it('caps basket chips, filters them, and asks before emptying a large basket', async () => {
    setApiOverride(createMockApi())
    const basket = useContextBasketStore()
    basket.addObjects(Array.from({ length: 150 }, (_, i) => `obj-${i}`))
    const wrapper = mount(ContextBuilderView)
    await flushPromises()
    const chips = () => wrapper.findAll('[data-testid^="remove-object-"]')

    expect(chips()).toHaveLength(60)
    await wrapper.find('[data-testid="show-more-objects"]').trigger('click')
    expect(chips()).toHaveLength(150)
    await wrapper.find('[data-testid="basket-chip-filter"]').setValue('obj-14')
    expect(chips()).toHaveLength(11)

    await wrapper.find('[data-testid="clear-basket-btn"]').trigger('click')
    expect(basket.totalCount).toBe(150)
    expect(wrapper.find('[data-testid="discard-basket-confirm-modal"]').exists()).toBe(true)
    await wrapper.find('[data-testid="confirm-discard-basket-btn"]').trigger('click')
    expect(basket.totalCount).toBe(0)
  })

  it('switches across the 4 left-pane tabs while keeping format/privacy options inline in the preview pane', async () => {
    setApiOverride(createMockApi())
    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(wrapper.find('[data-testid="context-left-tab-suggest"]').attributes('aria-selected')).toBe('true')
    await wrapper.find('[data-testid="context-left-tab-catalog"]').trigger('click')
    expect(wrapper.find('[data-testid="context-left-tab-catalog"]').attributes('aria-selected')).toBe('true')
    await wrapper.find('[data-testid="context-left-tab-basket"]').trigger('click')
    expect(wrapper.find('[data-testid="context-left-tab-basket"]').attributes('aria-selected')).toBe('true')
    await wrapper.find('[data-testid="context-left-tab-presets"]').trigger('click')
    expect(wrapper.find('[data-testid="context-left-tab-presets"]').attributes('aria-selected')).toBe('true')

    // Inline format & privacy options stay accessible regardless of left tab
    expect(wrapper.find('[data-testid="format-select"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="redact-hosts-toggle"]').exists()).toBe(true)

    // Preview card clips overflow and preview code shrinks inside compact laptop viewports
    const previewCard = wrapper.find('[data-testid="context-preview-card"]')
    expect(previewCard.classes()).toContain('overflow-hidden')
    const previewCode = wrapper.find('[data-testid="context-preview-code"]')
    expect(previewCode.classes()).toContain('lg:min-h-0')
    expect(previewCode.classes()).not.toContain('min-h-[240px]')
  })
})
