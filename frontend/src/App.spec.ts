import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App.vue'
import { useAppStore } from './stores/app'
import { resetApiOverride, setApiOverride, type TejonApi } from './types/api'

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
    getAIConfig: vi.fn(),
    saveAIConfig: vi.fn(),
    exportTeamBundle: vi.fn(),
    previewTeamBundle: vi.fn(),
    importTeamBundle: vi.fn(),
    eventsOn: vi.fn().mockReturnValue(() => {}),
    ...overrides,
  }
}

describe('App shell', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetApiOverride()
  })

  it('renders TejonMap brand title', () => {
    const wrapper = mount(App)
    expect(wrapper.text()).toContain('TejonMap')
  })

  it('does not call listServers while disclaimer is pending or vault is locked, and loads servers after unlock', async () => {
    const listServers = vi.fn().mockResolvedValue([])
    const getAppStatus = vi
      .fn()
      .mockResolvedValueOnce({
        disclaimer_accepted: false,
        disclaimer_accepted_at: '',
        passphrase_enabled: true,
        vault_unlocked: false,
      })
      .mockResolvedValueOnce({
        disclaimer_accepted: true,
        disclaimer_accepted_at: '2026-12-01T00:00:00Z',
        passphrase_enabled: true,
        vault_unlocked: false,
      })
      .mockResolvedValueOnce({
        disclaimer_accepted: true,
        disclaimer_accepted_at: '2026-12-01T00:00:00Z',
        passphrase_enabled: true,
        vault_unlocked: true,
      })

    setApiOverride(createMockApi({ getAppStatus, listServers }))

    const wrapper = mount(App)
    await flushPromises()

    expect(wrapper.find('[data-testid="disclaimer-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="locked-gate-placeholder"]').exists()).toBe(true)
    expect(listServers).not.toHaveBeenCalled()

    await wrapper.find('[data-testid="disclaimer-checkbox"]').setValue(true)
    await wrapper.find('[data-testid="disclaimer-accept-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="unlock-modal"]').exists()).toBe(true)
    expect(listServers).not.toHaveBeenCalled()

    await wrapper.find('[data-testid="vault-passphrase-input"]').setValue('correct-pass')
    await wrapper.find('[data-testid="unlock-modal"] form').trigger('submit.prevent')
    await flushPromises()

    expect(wrapper.find('[data-testid="unlock-modal"]').exists()).toBe(false)
    expect(listServers).toHaveBeenCalledTimes(1)
  })

  it('surfaces appStore.error when unlockVault fails without throwing an unhandled rejection', async () => {
    const listServers = vi.fn().mockResolvedValue([])
    const unlockVault = vi.fn().mockRejectedValue(new Error('invalid master passphrase'))
    const getAppStatus = vi.fn().mockResolvedValue({
      disclaimer_accepted: true,
      disclaimer_accepted_at: '2026-12-01T00:00:00Z',
      passphrase_enabled: true,
      vault_unlocked: false,
    })

    setApiOverride(createMockApi({ getAppStatus, listServers, unlockVault }))

    const wrapper = mount(App)
    const appStore = useAppStore()
    await flushPromises()

    expect(listServers).not.toHaveBeenCalled()

    await wrapper.find('[data-testid="vault-passphrase-input"]').setValue('wrong-pass')
    await wrapper.find('[data-testid="unlock-modal"] form').trigger('submit.prevent')
    await flushPromises()

    expect(unlockVault).toHaveBeenCalledWith('wrong-pass')
    expect(appStore.error).toBe('invalid master passphrase')
    expect(wrapper.find('[data-testid="unlock-modal"]').text()).toContain('invalid master passphrase')
    expect(listServers).not.toHaveBeenCalled()
  })
})
