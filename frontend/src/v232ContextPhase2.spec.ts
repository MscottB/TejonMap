import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ContextBuilderView from './views/ContextBuilderView.vue'
import { useContextPreview } from './composables/useContextPreview'
import { useContextBasketStore } from './stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
  type ExportRequest,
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
      content: `# Preview format=${req.format} routine=${req.routine_mode} omitKeys=${String(req.omit_target_keys)}`,
      char_count: 100,
      estimated_tokens: 25,
      privacy_summary: {
        row_data_included: false,
        secrets_redacted: true,
        hosts_anonymized: req.redact_hosts,
      },
      item_weights: [
        { kind: 'routine', id: 'rt-big', label: 'dbo.sp_BigSync', estimated_tokens: 900, percent: 75 },
        { kind: 'object', id: 'obj-1', label: 'dbo.Marcas', estimated_tokens: 300, percent: 25 },
      ],
      health: {
        total_tables: 1,
        total_routines: 1,
        tables_with_notes: 1,
        declared_fk_count: 0,
        inferred_rel_count: 2,
        routine_token_pct: req.routine_mode === 'summary' ? 20 : 75,
        routine_mode: req.routine_mode ?? 'full',
      },
    })),
    ...overrides,
  }
}

describe('v2.32.0 Fase 2: M-Schema, Routine Compression, Health Strip, Batch Labels & Debounce', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    vi.useRealTimers()
    resetApiOverride()
  })

  it('supports M-Schema format, routine summary mode, omit_target_keys=true, health strip 1-click compression, weights removal, and chip token badges', async () => {
    const previewAIContext = vi.fn().mockImplementation(async (req: ExportRequest) => ({
      content: `# ${req.format}:${req.routine_mode}`,
      char_count: 80,
      estimated_tokens: 20,
      privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: req.redact_hosts },
      item_weights: [
        { kind: 'routine', id: 'rt-big', label: 'dbo.sp_BigSync', estimated_tokens: 900, percent: 75 },
        { kind: 'object', id: 'obj-1', label: 'dbo.Marcas', estimated_tokens: 300, percent: 25 },
      ],
      health: {
        total_tables: 1,
        total_routines: 1,
        tables_with_notes: 1,
        declared_fk_count: 0,
        inferred_rel_count: 2,
        routine_token_pct: req.routine_mode === 'summary' ? 20 : 75,
        routine_mode: req.routine_mode ?? 'full',
      },
    }))
    setApiOverride(buildApi({ previewAIContext }))

    const basket = useContextBasketStore()
    basket.addObject('obj-1', 'dbo.Marcas')
    basket.addRoutine('rt-big', 'dbo.sp_BigSync')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    expect(previewAIContext).toHaveBeenLastCalledWith(
      expect.objectContaining({
        format: 'markdown',
        routine_mode: 'full',
        omit_target_keys: true,
      })
    )

    // Health strip renders metrics and 1-click SP compression button when routine_token_pct >= 60
    const healthStrip = wrapper.find('[data-testid="context-health-strip"]')
    expect(healthStrip.exists()).toBe(true)
    expect(healthStrip.text()).toContain('1/1')
    expect(healthStrip.text()).toContain('75%')

    await wrapper.find('[data-testid="switch-routine-summary-btn"]').trigger('click')
    await flushPromises()
    expect(basket.routineMode).toBe('summary')
    expect(previewAIContext).toHaveBeenLastCalledWith(
      expect.objectContaining({
        routine_mode: 'summary',
      })
    )

    // Switch to M-Schema format
    await wrapper.find('[data-testid="format-select"]').setValue('mschema')
    await flushPromises()
    expect(previewAIContext).toHaveBeenLastCalledWith(
      expect.objectContaining({
        format: 'mschema',
        routine_mode: 'summary',
        omit_target_keys: true,
      })
    )

    // Per-chip token badge in Basket tab
    await wrapper.find('[data-testid="context-left-tab-basket"]').trigger('click')
    expect(wrapper.find('[data-testid="chip-tokens-rt-big"]').text()).toContain('~900 tok')
    expect(wrapper.find('[data-testid="chip-tokens-obj-1"]').text()).toContain('~300 tok')

    // Expand weights list and remove routine directly from health strip
    await wrapper.find('[data-testid="toggle-weights-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="context-weights-list"]').exists()).toBe(true)
    await wrapper.find('[data-testid="remove-weight-routine-rt-big"]').trigger('click')
    await flushPromises()
    expect(basket.routineIds).not.toContain('rt-big')
  })

  it('uses batch resolveCatalogLabels when expanding FKs instead of N+1 getObjectDetail calls', async () => {
    const expandOneHopFK = vi.fn().mockResolvedValue(['obj-1', 'obj-2', 'obj-3'])
    const resolveCatalogLabels = vi.fn().mockResolvedValue({
      'obj-2': 'dbo.Personas',
      'obj-3': 'dbo.Casinos',
    })
    const getObjectDetail = vi.fn()
    setApiOverride(buildApi({ expandOneHopFK, resolveCatalogLabels, getObjectDetail }))

    const basket = useContextBasketStore()
    basket.addObject('obj-1', 'dbo.Marcas')

    const wrapper = mount(ContextBuilderView)
    await flushPromises()

    await wrapper.find('[data-testid="context-left-tab-basket"]').trigger('click')
    await wrapper.find('[data-testid="expand-fk-btn"]').trigger('click')
    await flushPromises()

    expect(resolveCatalogLabels).toHaveBeenCalledTimes(1)
    expect(resolveCatalogLabels).toHaveBeenCalledWith(
      expect.objectContaining({
        object_ids: ['obj-2', 'obj-3'],
      })
    )
    expect(getObjectDetail).not.toHaveBeenCalled()
    expect(basket.labelFor('obj-2')).toBe('dbo.Personas')
    expect(basket.labelFor('obj-3')).toBe('dbo.Casinos')
  })

  it('useContextPreview coalesces rapid scheduleRefreshPreview calls with debounceMs and flushes immediately on ensureFreshPreview', async () => {
    vi.useFakeTimers()
    const previewAIContext = vi.fn().mockImplementation(async (req: ExportRequest) => ({
      content: `count=${req.object_ids.length}`,
      char_count: 10,
      estimated_tokens: 3,
      privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: true },
    }))
    setApiOverride(buildApi({ previewAIContext }))

    const basket = useContextBasketStore()
    const errRef = ref<string | null>(null)
    const statusRef = ref<string | null>(null)
    const t = ((k: string) => k) as unknown as Parameters<typeof useContextPreview>[0]

    const ctrl = useContextPreview(t, errRef, statusRef, { debounceMs: 200 })

    // 4 rapid mutations within 200ms should coalesce into 1 RPC call.
    basket.addObject('o1', 'dbo.T1')
    ctrl.scheduleRefreshPreview()
    basket.addObject('o2', 'dbo.T2')
    ctrl.scheduleRefreshPreview()
    basket.addObject('o3', 'dbo.T3')
    ctrl.scheduleRefreshPreview()
    basket.addObject('o4', 'dbo.T4')
    ctrl.scheduleRefreshPreview()

    expect(previewAIContext).toHaveBeenCalledTimes(0)
    await vi.advanceTimersByTimeAsync(200)
    await flushPromises()
    expect(previewAIContext).toHaveBeenCalledTimes(1)
    expect(ctrl.preview.value?.content).toBe('count=4')

    // Another mutation followed immediately by ensureFreshPreview() flushes without waiting for timer.
    basket.addObject('o5', 'dbo.T5')
    ctrl.scheduleRefreshPreview()
    expect(previewAIContext).toHaveBeenCalledTimes(1)

    const fresh = await ctrl.ensureFreshPreview()
    expect(fresh?.content).toBe('count=5')
    expect(previewAIContext).toHaveBeenCalledTimes(2)

    // Advancing timers afterwards must not fire a duplicate call.
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()
    expect(previewAIContext).toHaveBeenCalledTimes(2)
  })
})
