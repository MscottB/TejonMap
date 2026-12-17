import { createPinia, setActivePinia } from 'pinia'
import { mount, flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AISettingsModal from './AISettingsModal.vue'
import { useAppStore } from '../stores/app'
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
    setActivePinia(createPinia())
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
      'claude-sonnet-5-5'
    )
    expect(wrapper.find('[data-testid="ai-delete-key-btn"]').exists()).toBe(false)

    // Switch to OpenRouter -> stale claude-3.7-sonnet is absent
    await wrapper.find('[data-testid="ai-provider-select"]').setValue('openrouter')
    await flushPromises()
    expect(wrapper.text()).not.toContain('claude-3.7-sonnet')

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
    await chips[1]!.trigger('click')
    expect((wrapper.find('[data-testid="ai-model-input"]').element as HTMLInputElement).value).toBe('o4-mini')

    await wrapper.find('[data-testid="ai-delete-key-btn"]').trigger('click')
    await flushPromises()
    expect(deleteAIAPIKey).not.toHaveBeenCalled()
    await wrapper.find('[data-testid="confirm-delete-ai-key-btn"]').trigger('click')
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

  it('clears transient api_key and switches base_url/model cleanly on preset change including empty azure URL', async () => {
    const wrapper = mount(AISettingsModal, {
      props: { open: true },
    })
    await flushPromises()

    await wrapper.find('[data-testid="ai-apikey-input"]').setValue('secret-openai-key')
    await wrapper.find('[data-testid="ai-provider-select"]').setValue('custom')
    await flushPromises()
    expect((wrapper.find('[data-testid="ai-apikey-input"]').element as HTMLInputElement).value).toBe('')
    expect((wrapper.find('[data-testid="ai-base-url-input"]').element as HTMLInputElement).value).toBe('')

    await wrapper.find('[data-testid="ai-provider-select"]').setValue('azure')
    await flushPromises()
    expect((wrapper.find('[data-testid="ai-base-url-input"]').element as HTMLInputElement).value).toBe('')
    expect(wrapper.text()).toContain('openai.azure.com')
    expect(wrapper.text()).toContain('esquema')
  })

  it('resets testing and loadingModels flags immediately on preset change or modal close and discards stale responses', async () => {
    let resolveModels!: (models: string[]) => void
    let resolveTest!: (res: Awaited<ReturnType<NonNullable<TejonApi['testAIConnection']>>>) => void
    const listAIModels = vi.fn().mockImplementation(
      () => new Promise<string[]>((r) => {
        resolveModels = r
      })
    )
    const testAIConnection = vi.fn().mockImplementation(
      () => new Promise<Awaited<ReturnType<NonNullable<TejonApi['testAIConnection']>>>>((r) => {
        resolveTest = r
      })
    )
    setApiOverride(makeMockApi({ listAIModels, testAIConnection }))

    const wrapper = mount(AISettingsModal, { props: { open: true } })
    await flushPromises()

    // Start Detect Models then switch preset before it resolves
    await wrapper.find('[data-testid="ai-load-models-btn"]').trigger('click')
    expect((wrapper.find('[data-testid="ai-load-models-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    await wrapper.find('[data-testid="ai-provider-select"]').setValue('anthropic')
    await flushPromises()
    // Flag must immediately reset even though prior request never settled
    expect((wrapper.find('[data-testid="ai-load-models-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    // Resolving old OpenAI model list must NOT inject into Anthropic chips
    resolveModels(['gpt-stale-only'])
    await flushPromises()
    expect(wrapper.text()).not.toContain('gpt-stale-only')

    // Start Test Connection then close modal before it settles
    await wrapper.find('[data-testid="ai-test-btn"]').trigger('click')
    expect((wrapper.find('[data-testid="ai-test-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    await wrapper.setProps({ open: false })
    await flushPromises()
    await wrapper.setProps({ open: true })
    await flushPromises()
    expect((wrapper.find('[data-testid="ai-test-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    resolveTest({
      ok: true,
      latency_ms: 10,
      provider_id: 'anthropic',
      endpoint: 'https://api.anthropic.com/v1/models',
      model: 'claude-sonnet-5-5',
      model_verified: true,
      available_models: [],
      message: 'Stale test result',
    })
    await flushPromises()
    expect(wrapper.text()).not.toContain('Stale test result')
  })

  it('enforces enterprise_policy disable_remote_ai: disables remote presets, blocks remote URLs, and allows loopback presets', async () => {
    const saveAIConfig = vi.fn().mockResolvedValue(undefined)
    const testAIConnection = vi.fn().mockResolvedValue({
      ok: true,
      latency_ms: 12,
      provider_id: 'ollama',
      endpoint: 'http://localhost:11434/v1/models',
      model: 'llama3.1',
      model_verified: true,
      available_models: ['llama3.1'],
      message: 'OK',
    })
    const listAIModels = vi.fn().mockResolvedValue(['llama3.1'])
    setApiOverride(makeMockApi({ saveAIConfig, testAIConnection, listAIModels }))

    const appStore = useAppStore()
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
        disable_remote_ai: true,
        enforce_host_redaction: false,
      },
    }

    const wrapper = mount(AISettingsModal, { props: { open: true } })
    await flushPromises()

    expect(wrapper.find('[data-testid="ai-remote-policy-banner"]').exists()).toBe(true)

    const optionDisabledMap = Object.fromEntries(
      wrapper
        .find('[data-testid="ai-provider-select"]')
        .findAll('option')
        .map((opt) => [opt.attributes('value'), (opt.element as HTMLOptionElement).disabled])
    )
    expect(optionDisabledMap.openai).toBe(true)
    expect(optionDisabledMap.gemini).toBe(true)
    expect(optionDisabledMap.anthropic).toBe(true)
    expect(optionDisabledMap.azure).toBe(true)
    expect(optionDisabledMap.openrouter).toBe(true)
    expect(optionDisabledMap.ollama).toBe(false)
    expect(optionDisabledMap.lmstudio).toBe(false)
    expect(optionDisabledMap.custom).toBe(false)

    // Existing remote OpenAI URL must block test, detect models, and enabled save
    expect((wrapper.find('[data-testid="ai-test-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((wrapper.find('[data-testid="ai-load-models-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((wrapper.find('[data-testid="ai-save-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()
    expect(saveAIConfig).not.toHaveBeenCalled()

    // Editing URL on existing preset to loopback clears warning and keeps save consistent with test
    await wrapper.find('[data-testid="ai-base-url-input"]').setValue('http://localhost:11434/v1')
    await flushPromises()
    expect(wrapper.find('[data-testid="ai-remote-url-warning"]').exists()).toBe(false)
    expect((wrapper.find('[data-testid="ai-test-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    expect((wrapper.find('[data-testid="ai-save-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    // Custom preset with remote URL remains blocked
    await wrapper.find('[data-testid="ai-provider-select"]').setValue('custom')
    await wrapper.find('[data-testid="ai-base-url-input"]').setValue('https://remote.example.com/v1')
    await flushPromises()
    expect((wrapper.find('[data-testid="ai-test-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((wrapper.find('[data-testid="ai-save-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    // Custom preset with loopback IPv4 URL is allowed
    await wrapper.find('[data-testid="ai-base-url-input"]').setValue('http://127.0.0.1:8080/v1')
    await wrapper.find('[data-testid="ai-model-input"]').setValue('local-qwen')
    await flushPromises()
    expect((wrapper.find('[data-testid="ai-test-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    expect((wrapper.find('[data-testid="ai-save-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    // Ollama loopback preset works end-to-end
    await wrapper.find('[data-testid="ai-provider-select"]').setValue('ollama')
    await flushPromises()
    expect((wrapper.find('[data-testid="ai-base-url-input"]').element as HTMLInputElement).value).toBe(
      'http://localhost:11434/v1'
    )
    expect((wrapper.find('[data-testid="ai-test-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    expect((wrapper.find('[data-testid="ai-load-models-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    expect((wrapper.find('[data-testid="ai-save-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    await wrapper.find('[data-testid="ai-test-btn"]').trigger('click')
    await flushPromises()
    expect(testAIConnection).toHaveBeenCalledTimes(1)

    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()
    expect(saveAIConfig).toHaveBeenCalledWith(
      expect.objectContaining({
        enabled: true,
        provider_id: 'ollama',
        base_url: 'http://localhost:11434/v1',
      }),
      ''
    )
  })
})
