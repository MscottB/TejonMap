import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import SmartContextPanel from './components/SmartContextPanel.vue'
import ContextBuilderView from './views/ContextBuilderView.vue'
import { useContextBasketStore } from './stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
  type ContextRelationDiscoveryResult,
  type ExportRequest,
  type SmartContextRequest,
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
      content: `# TejonMap AI Context\ninferred=${String(req.include_inferred_relations)}`,
      char_count: 42,
      estimated_tokens: 11,
      privacy_summary: {
        row_data_included: false,
        secrets_redacted: true,
        hosts_anonymized: req.redact_hosts,
      },
    })),
    ...overrides,
  }
}

describe('v2.31.0 Fase 1: Smart Context & Inferred Relations', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('SmartContextPanel supports sql_code mode, include_inferred_relations toggle, and new reason labels', async () => {
    const suggestSmartContext = vi.fn().mockImplementation(async (req: SmartContextRequest) => ({
      query: req.query,
      server_ids: ['srv-1'],
      database_ids: ['db-1'],
      object_ids: ['obj-ped', 'obj-cli', 'obj-suc', 'obj-cat'],
      routine_ids: ['rt-1'],
      saved_query_ids: [],
      labels: {
        'obj-ped': 'dbo.Pedidos',
        'obj-cli': 'dbo.Clientes',
        'obj-suc': 'dbo.Sucursales',
        'obj-cat': 'dbo.Categorias',
        'rt-1': 'dbo.usp_Cierre',
      },
      items: [
        { kind: 'object', id: 'obj-ped', label: 'dbo.Pedidos', server_id: 'srv-1', database_id: 'db-1', database_name: 'Ventas', reason: 'code_match', score: 10, estimated_tokens: 120 },
        { kind: 'object', id: 'obj-cli', label: 'dbo.Clientes', server_id: 'srv-1', database_id: 'db-1', database_name: 'Ventas', reason: 'join_neighbor', score: 8, estimated_tokens: 100 },
        { kind: 'object', id: 'obj-suc', label: 'dbo.Sucursales', server_id: 'srv-1', database_id: 'db-1', database_name: 'Ventas', reason: 'key_column_match', score: 6, estimated_tokens: 80 },
        { kind: 'object', id: 'obj-cat', label: 'dbo.Categorias', server_id: 'srv-1', database_id: 'db-1', database_name: 'Ventas', reason: 'virtual_relation', score: 9, estimated_tokens: 70 },
        { kind: 'routine', id: 'rt-1', label: 'dbo.usp_Cierre', server_id: 'srv-1', database_id: 'db-1', database_name: 'Ventas', reason: 'routine_table', score: 7, estimated_tokens: 200 },
      ],
      estimated_tokens: 570,
      token_budget: req.token_budget,
      omitted_count: 0,
    }))
    setApiOverride(buildApi({ suggestSmartContext }))

    const wrapper = mount(SmartContextPanel)
    await flushPromises()

    await wrapper.find('[data-testid="smart-context-mode-sql"]').trigger('click')
    const textarea = wrapper.find('[data-testid="smart-context-sql-input"]')
    expect(textarea.exists()).toBe(true)
    await textarea.setValue('SELECT * FROM dbo.Pedidos p JOIN dbo.Clientes c ON p.IdCliente = c.IdCliente')
    await wrapper.find('[data-testid="smart-context-search-btn"]').trigger('click')
    await flushPromises()

    expect(suggestSmartContext).toHaveBeenCalledWith(
      expect.objectContaining({
        mode: 'sql_code',
        include_inferred_relations: true,
      })
    )
    expect(wrapper.text()).toContain('Detectado en código')
    expect(wrapper.text()).toContain('Vecino por JOIN')
    expect(wrapper.text()).toContain('Clave compartida')
    expect(wrapper.text()).toContain('Relación virtual')
    expect(wrapper.text()).toContain('Tabla usada por SP')

    await wrapper.find('[data-testid="smart-context-include-inferred"]').setValue(false)
    await wrapper.find('[data-testid="smart-context-search-btn"]').trigger('click')
    await flushPromises()

    expect(suggestSmartContext).toHaveBeenLastCalledWith(
      expect.objectContaining({
        mode: 'sql_code',
        include_inferred_relations: false,
      })
    )
  })

  it('ContextBuilderView shows missing SP tables banner when starting from an SP only and adds them in 1 click', async () => {
    const discovery: ContextRelationDiscoveryResult = {
      related_tables: [
        {
          id: 'obj-marcas',
          label: 'dbo.Marcas',
          database_id: 'db-pacs',
          database_name: 'PACS',
          server_id: 'srv-1',
          group: 'routine_table',
          confidence: 'alta',
          evidence: 'Usada por dbo.sp_Genera_Marcas',
          access_kind: 'WRITE',
        },
      ],
      missing_routine_tables: [
        {
          id: 'obj-marcas',
          label: 'dbo.Marcas',
          database_id: 'db-pacs',
          database_name: 'PACS',
          server_id: 'srv-1',
          group: 'routine_table',
          confidence: 'alta',
          evidence: 'Usada por dbo.sp_Genera_Marcas',
          access_kind: 'WRITE',
        },
      ],
      related_routines: [],
      related_queries: [],
      relations: [],
      dismissed_count: 0,
    }
    const discoverContextRelations = vi.fn().mockResolvedValue(discovery)
    setApiOverride(buildApi({ discoverContextRelations }))

    const basket = useContextBasketStore()
    basket.addRoutine('rt-gen', 'dbo.sp_Genera_Marcas')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    await wrapper.find('[data-testid="context-left-tab-basket"]').trigger('click')
    expect(wrapper.find('[data-testid="missing-routine-tables-banner"]').exists()).toBe(true)

    await wrapper.find('[data-testid="add-missing-routine-tables-btn"]').trigger('click')
    await flushPromises()

    expect(basket.objectIds).toContain('obj-marcas')
    expect(basket.labelFor('obj-marcas')).toBe('dbo.Marcas')
  })

  it('ContextRelationsDrawer filters by FK direction/inferred, confirms/dismisses/resets relations, and toggles include_inferred_relations in preview', async () => {
    const discovery: ContextRelationDiscoveryResult = {
      related_tables: [
        {
          id: 'obj-parent',
          label: 'dbo.Personas',
          database_id: 'db-1',
          database_name: 'PACS',
          server_id: 'srv-1',
          group: 'fk_parent',
          confidence: 'alta',
          evidence: 'FK_Marcas_Personas',
        },
        {
          id: 'obj-child',
          label: 'dbo.MarcasDetalle',
          database_id: 'db-1',
          database_name: 'PACS',
          server_id: 'srv-1',
          group: 'fk_child',
          confidence: 'alta',
          evidence: 'FK_Detalle_Marcas',
        },
        {
          id: 'obj-join',
          label: 'dbo.Casinos',
          database_id: 'db-1',
          database_name: 'PACS',
          server_id: 'srv-1',
          group: 'routine_join',
          confidence: 'alta',
          evidence: 'JOIN en sp_Marcas',
        },
      ],
      missing_routine_tables: [],
      related_routines: [],
      related_queries: [],
      relations: [
        {
          key: 'db-1:dbo.marcas.cod_casino->dbo.casinos.cod_casino',
          server_id: 'srv-1',
          database_id: 'db-1',
          database_name: 'PACS',
          src_object_id: 'obj-marcas',
          src_object_name: 'dbo.Marcas',
          src_column: 'cod_casino',
          dst_object_id: 'obj-join',
          dst_object_name: 'dbo.Casinos',
          dst_column: 'cod_casino',
          source: 'routine_join',
          confidence: 'alta',
          evidence: 'JOIN en sp_Marcas',
          join_snippet: 'm.cod_casino = c.cod_casino',
          confirmed: false,
        },
      ],
      dismissed_count: 1,
    }
    const discoverContextRelations = vi.fn().mockResolvedValue(discovery)
    const confirmVirtualRelation = vi.fn().mockResolvedValue({
      id: 'dep-1',
      source_kind: 'column',
      source_key: 'k1',
      target_kind: 'column',
      target_key: 'k2',
      dep_type: 'virtual_fk',
      notes: '',
      source: 'virtual_fk',
      created_at: '',
      updated_at: '',
    })
    const dismissInferredRelation = vi.fn().mockResolvedValue(undefined)
    const resetDismissedRelations = vi.fn().mockResolvedValue(undefined)
    const previewAIContext = vi.fn().mockImplementation(async (req: ExportRequest) => ({
      content: `# Preview inferred=${String(req.include_inferred_relations)}`,
      char_count: 30,
      estimated_tokens: 8,
      privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: req.redact_hosts },
    }))
    setApiOverride(
      buildApi({
        discoverContextRelations,
        confirmVirtualRelation,
        dismissInferredRelation,
        resetDismissedRelations,
        previewAIContext,
      })
    )

    const basket = useContextBasketStore()
    basket.addObject('obj-marcas', 'dbo.Marcas')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    await wrapper.find('[data-testid="context-left-tab-basket"]').trigger('click')
    await wrapper.find('[data-testid="toggle-relations-panel-btn"]').trigger('click')

    // Filter to FK Parents only
    await wrapper.find('[data-testid="relations-filter-fk_parent"]').trigger('click')
    expect(wrapper.find('[data-testid="relations-drawer-body"]').text()).toContain('dbo.Personas')
    expect(wrapper.find('[data-testid="relations-drawer-body"]').text()).not.toContain('dbo.MarcasDetalle')

    // Select all visible (dbo.Personas) and add
    await wrapper.find('[data-testid="relations-select-all-tables-btn"]').trigger('click')
    await wrapper.find('[data-testid="add-selected-related-tables-btn"]').trigger('click')
    await flushPromises()
    expect(basket.objectIds).toContain('obj-parent')

    // Switch to Edges tab and test confirm, dismiss, reset
    await wrapper.find('[data-testid="relations-tab-edges"]').trigger('click')
    const edgeKey = discovery.relations[0]!.key
    await wrapper.find(`[data-testid="confirm-virtual-rel-${edgeKey}"]`).trigger('click')
    await flushPromises()
    expect(confirmVirtualRelation).toHaveBeenCalledWith(
      expect.objectContaining({
        relation_key: edgeKey,
        src_object_name: 'dbo.Marcas',
        dst_object_name: 'dbo.Casinos',
      })
    )

    await wrapper.find(`[data-testid="dismiss-inferred-rel-${edgeKey}"]`).trigger('click')
    await flushPromises()
    expect(dismissInferredRelation).toHaveBeenCalledWith(edgeKey)

    await wrapper.find('[data-testid="reset-dismissed-rels-btn"]').trigger('click')
    await flushPromises()
    expect(resetDismissedRelations).toHaveBeenCalled()

    // Toggle include-inferred-toggle -> previewAIContext receives include_inferred_relations: false
    await wrapper.find('[data-testid="include-inferred-toggle"]').setValue(false)
    await flushPromises()
    expect(previewAIContext).toHaveBeenLastCalledWith(
      expect.objectContaining({
        include_inferred_relations: false,
      })
    )
  })
})
