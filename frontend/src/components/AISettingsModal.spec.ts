import { mount, flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AISettingsModal from './AISettingsModal.vue'
import { resetApiOverride, setApiOverride, type TejonApi } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function makeMockApi(overrides: Partial<TejonApi> = {}): TejonApi {
  return {
    ...createFallbackMockApi(),
    getAIConfig: vi.fn().mockResolvedValue({
      enabled: true,
      provider_id: 'openai',
      base_url: 'https://api.openai.com/v1',
      model: 'gpt-4o-mini',
      timeout_seconds: 120,
      response_language: 'auto',
      has_api_key: true,
      saved_key_providers: ['openai'],
    }),
    saveAIConfig: vi.fn().mockResolvedValue(undefined),
    deleteAIAPIKey: vi.fn().mockResolvedValue(undefined),
    testAIConnection: vi.fn().mockResolvedValue({
      ok: true,
      latency_ms: 85,
      provider_id: 'openai',
      endpoint: 'https://api.openai.com/v1/models',
      model: 'gpt-4o-mini',
      model_verified: true,
      available_models: ['gpt-4o-mini', 'gpt-4.1'],
      message: 'Conexión verificada correctamente.',
    }),
    listAIModels: vi.fn().mockResolvedValue(['gpt-4o-mini', 'gpt-4.1', 'o4-mini']),
    ...overrides,
  }
}

describe('AISettingsModal', () => {
  beforeEach(() => {
    setApiOverride(makeMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('tracks saved keys per provider, switches presets cleanly, and toggles key visibility', async () => {
    const wrapper = mount(AISettingsModal, { props: { open: true } })
    await flushPromises()

    expect(wrapper.find('[data-testid="ai-delete-key-btn"]').exists()).toBe(true)

    const toggleBtn = wrapper.find('[data-testid="ai-toggle-key-btn"]')
    const keyInput = wrapper.find('[data-testid="ai-apikey-input"]').element as HTMLInputElement
    expect(toggleBtn.attributes('aria-pressed')).toBe('false')
    expect(keyInput.type).toBe('password')

    await toggleBtn.trigger('click')
    expect(toggleBtn.attributes('aria-pressed')).toBe('true')
    expect(keyInput.type).toBe('text')

    // Switch to Anthropic -> updates Base URL & default model, saved key status updates cleanly
    await wrapper.find('[data-testid="ai-provider-select"]').setValue('anthropic')
    await flushPromises()
    expect((wrapper.find('[data-testid="ai-base-url-input"]').element as HTMLInputElement).value).toBe(
      'https://api.anthropic.com/v1'
    )
    expect((wrapper.find('[data-testid="ai-model-input"]').element as HTMLInputElement).value).toBe(
      'claude-3-7-sonnet-latest'
    )
    expect(wrapper.find('[data-testid="ai-delete-key-btn"]').exists()).toBe(false)

    // Switch to Ollama -> local preset shows optional key notice
    await wrapper.find('[data-testid="ai-provider-select"]').setValue('ollama')
    await flushPromises()
    expect((wrapper.find('[data-testid="ai-base-url-input"]').element as HTMLInputElement).value).toBe(
      'http://localhost:11434/v1'
    )
    expect(wrapper.text()).toContain('Local')
  })

  it('tests connection, detects models into chips, deletes saved key, and saves advanced options', async () => {
    const testAIConnection = vi
      .fn()
      .mockResolvedValueOnce({
        ok: true,
        latency_ms: 64,
        provider_id: 'openai',
        endpoint: 'https://api.openai.com/v1/models',
        model: 'gpt-4o-mini',
        model_verified: true,
        available_models: ['gpt-4o-mini', 'gpt-4.1'],
        message: 'Conexión verificada correctamente.',
      })
      .mockResolvedValueOnce({
        ok: false,
        status_code: 401,
        latency_ms: 31,
        provider_id: 'openai',
        endpoint: 'https://api.openai.com/v1/models',
        model: 'gpt-4o-mini',
        model_verified: false,
        error_code: 'auth_failed',
        message: 'Autenticación rechazada',
        hint: 'Revisa la API Key.',
      })
    const listAIModels = vi.fn().mockResolvedValue(['gpt-4o-mini', 'o4-mini'])
    const deleteAIAPIKey = vi.fn().mockResolvedValue(undefined)
    const saveAIConfig = vi.fn().mockResolvedValue(undefined)

    setApiOverride(makeMockApi({ testAIConnection, listAIModels, deleteAIAPIKey, saveAIConfig }))

    const wrapper = mount(AISettingsModal, { props: { open: true } })
    await flushPromises()

    await wrapper.find('[data-testid="ai-test-btn"]').trigger('click')
    await flushPromises()
    expect(testAIConnection).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="ai-test-result"]').text()).toContain('64 ms')
    expect(wrapper.find('[data-testid="ai-test-result"]').text()).toContain('gpt-4o-mini')

    await wrapper.find('[data-testid="ai-test-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="ai-test-result"]').text()).toContain('Revisa la API Key.')

    await wrapper.find('[data-testid="ai-load-models-btn"]').trigger('click')
    await flushPromises()
    expect(listAIModels).toHaveBeenCalledTimes(1)
    const chips = wrapper.findAll('[data-testid="ai-discovered-models"] button')
    expect(chips.map((c) => c.text())).toEqual(['gpt-4o-mini', 'o4-mini'])
    await chips[1].trigger('click')
    expect((wrapper.find('[data-testid="ai-model-input"]').element as HTMLInputElement).value).toBe('o4-mini')

    await wrapper.find('[data-testid="ai-delete-key-btn"]').trigger('click')
    await flushPromises()
    expect(deleteAIAPIKey).toHaveBeenCalledWith('openai')
    expect(wrapper.find('[data-testid="ai-delete-key-btn"]').exists()).toBe(false)

    await wrapper.find('[data-testid="ai-response-lang-select"]').setValue('es')
    await wrapper.find('[data-testid="ai-timeout-input"]').setValue('240')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(saveAIConfig).toHaveBeenCalledWith(
      expect.objectContaining({
        enabled: true,
        provider_id: 'openai',
        model: 'o4-mini',
        response_language: 'es',
        timeout_seconds: 240,
      }),
      ''
    )
  })
})
