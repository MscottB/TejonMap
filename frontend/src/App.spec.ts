import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App.vue'
import { useAppStore } from './stores/app'
import { useServersStore } from './stores/servers'
import {
  resetApiOverride,
  setApiOverride,
  type ScanDoneEvent,
  type ScanProgressEvent,
  type TejonApi,
} from './types/api'
import { createFallbackMockApi } from './types/mockApi'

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
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('renders TejonMap brand title', () => {
    const wrapper = mount(App)
    expect(wrapper.text()).toContain('TejonMap')
  })

  it('renders startup-error-banner when Wails bridge is unavailable', async () => {
    resetApiOverride()
    const wrapper = mount(App)
    await flushPromises()

    const banner = wrapper.find('[data-testid="startup-error-banner"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('Wails')
  })

  it('renders irreversible DPAPI/Credential Manager warning in UnlockModal setup mode', async () => {
    const wrapper = mount(App)
    const appStore = useAppStore()
    await flushPromises()

    appStore.showPassphraseSetup = true
    await flushPromises()

    const warn = wrapper.find('[data-testid="passphrase-irreversible-warning"]')
    expect(warn.exists()).toBe(true)
    expect(warn.text()).toContain('DPAPI')
    expect(warn.text()).toContain('Credenciales')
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

  it('keeps scan event listeners active when switching away from ServersView and unbinds on App unmount', async () => {
    const handlers: {
      progress: ((evt: ScanProgressEvent) => void) | null
      done: ((evt: ScanDoneEvent) => void) | null
    } = { progress: null, done: null }
    const unsubProgress = vi.fn()
    const unsubWarning = vi.fn()
    const unsubDone = vi.fn()

    const baseSrv = {
      id: 'srv-1',
      name: 'Prod SQL 01',
      engine: 'mssql' as const,
      engine_version: '',
      engine_major_version: 0,
      engine_edition: '',
      host: '10.0.0.10',
      port: 1433,
      instance_name: '',
      default_db: 'master',
      auth_mode: 'sql' as const,
      username: 'ro',
      tls_mode: 'true' as const,
      trust_server_cert: true,
      save_password: true,
      has_saved_password: true,
      ro_override_allowed: false,
      last_audit_status: 'green' as const,
      last_audit_json: '',
      last_scanned_at: '',
      database_count: 0,
    }
    const listServers = vi
      .fn()
      .mockResolvedValueOnce([{ ...baseSrv, scanning: true }])
      .mockResolvedValue([{ ...baseSrv, scanning: false }])

    setApiOverride(
      createMockApi({
        listServers,
        eventsOn: vi.fn().mockImplementation((eventName, cb) => {
          if (eventName === 'scan:progress') {
            handlers.progress = cb as (evt: ScanProgressEvent) => void
            return unsubProgress
          }
          if (eventName === 'scan:warning') return unsubWarning
          if (eventName === 'scan:done') {
            handlers.done = cb as (evt: ScanDoneEvent) => void
            return unsubDone
          }
          return () => {}
        }),
      })
    )

    const wrapper = mount(App)
    const appStore = useAppStore()
    const serversStore = useServersStore()
    await flushPromises()

    // Navigate away from ServersView to ExplorerView (unmounts ServersView).
    appStore.setActiveTab('explorer')
    await flushPromises()
    expect(unsubProgress).not.toHaveBeenCalled()
    expect(unsubDone).not.toHaveBeenCalled()

    handlers.progress?.({
      scan_run_id: 'run-bg',
      server_id: 'srv-1',
      phase: 'database',
      database: 'ERP',
      current: 1,
      total: 2,
      percent: 60,
      message: 'Escaneando ERP en segundo plano',
    })
    await flushPromises()
    expect(serversStore.scanProgress['srv-1']?.percent).toBe(60)

    handlers.done?.({
      scan_run_id: 'run-bg',
      server_id: 'srv-1',
      status: 'completed',
      db_count: 2,
      object_count: 10,
      routine_count: 3,
    })
    await flushPromises()
    expect(serversStore.lastScanDone['srv-1']?.status).toBe('completed')
    expect(serversStore.servers[0]?.scanning).toBe(false)

    // Unmounting App cleans up listeners.
    wrapper.unmount()
    expect(unsubProgress).toHaveBeenCalledTimes(1)
    expect(unsubWarning).toHaveBeenCalledTimes(1)
    expect(unsubDone).toHaveBeenCalledTimes(1)
  })

  it('preserves active tab state with KeepAlive, renders background watermark, and toggles AboutModal with Escape', async () => {
    const openReleasePage = vi.fn().mockResolvedValue(undefined)
    setApiOverride(createMockApi({ openReleasePage }))
    const wrapper = mount(App, { attachTo: document.body })
    await flushPromises()

    // Background watermark uses tejonmap-logo.png
    const watermarkImg = wrapper.find('[data-testid="app-watermark"] img')
    expect(watermarkImg.exists()).toBe(true)
    expect(watermarkImg.attributes('src')).toContain('tejonmap-logo.png')

    // KeepAlive preserves ExplorerView input across tab switches
    await wrapper.find('[data-testid="nav-explorer"]').trigger('click')
    await flushPromises()
    const searchInput = wrapper.find('[data-testid="explorer-search-input"]')
    await searchInput.setValue('facturas_pendientes')

    await wrapper.find('[data-testid="nav-context"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="explorer-search-input"]').exists()).toBe(false)

    await wrapper.find('[data-testid="nav-explorer"]').trigger('click')
    await flushPromises()
    expect((wrapper.find('[data-testid="explorer-search-input"]').element as HTMLInputElement).value).toBe(
      'facturas_pendientes'
    )

    // AboutModal opens from SidebarNav, shows Git build version, license/4-layer info, and closes on Escape
    await wrapper.find('[data-testid="nav-about-btn"]').trigger('click')
    await flushPromises()
    const aboutModal = wrapper.find('[data-testid="about-modal"]')
    expect(aboutModal.exists()).toBe(true)
    expect(aboutModal.find('[data-testid="about-version-value"]').text()).toBe('1.0.0-dev')
    expect(aboutModal.text()).toContain('Propietaria · © 2026 Inkun Software')
    expect(aboutModal.text()).toContain('Firewall de Solo Lectura en 4 Capas')
    expect(aboutModal.text()).toContain('mscottb.github.io/TejonMap')
    await aboutModal.find('[data-testid="about-website-btn"]').trigger('click')
    await flushPromises()
    expect(openReleasePage).toHaveBeenCalledWith('https://mscottb.github.io/TejonMap/')

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[data-testid="about-modal"]').exists()).toBe(false)

    await wrapper.find('[data-testid="nav-help-btn"]').trigger('click')
    await flushPromises()
    const helpView = wrapper.find('[data-testid="help-view"]')
    expect(helpView.exists()).toBe(true)
    expect(helpView.text()).toContain('tejonmap_ro')
    wrapper.unmount()
  })

  it('localizes vault rate-limit errors and clears parent error when switching UnlockModal mode', async () => {
    setApiOverride(
      createMockApi({
        getAppStatus: vi.fn().mockResolvedValue({
          disclaimer_accepted: true,
          disclaimer_accepted_at: '2026-12-01T00:00:00Z',
          passphrase_enabled: true,
          vault_unlocked: true,
        }),
        changeMasterPassphrase: vi.fn().mockRejectedValue(
          new Error('too many failed passphrase attempts: retry in 15s')
        ),
      })
    )
    const wrapper = mount(App)
    await flushPromises()

    const appStore = useAppStore()
    appStore.vaultModalMode = 'change'
    await flushPromises()

    await wrapper.find('#unlock-current-pass').setValue('wrong-current')
    await wrapper.find('#unlock-passphrase').setValue('new-passphrase-1')
    await wrapper.find('#unlock-confirm-pass').setValue('new-passphrase-1')
    await wrapper.find('[data-testid="unlock-modal"] form').trigger('submit.prevent')
    await flushPromises()

    const modalText = wrapper.find('[data-testid="unlock-modal"]').text()
    expect(modalText).toContain('15s')
    expect(modalText.toLowerCase()).not.toContain('too many failed')

    await wrapper.find('[data-testid="vault-switch-mode-btn"]').trigger('click')
    await flushPromises()
    expect(appStore.error).toBeNull()
    expect(wrapper.find('[data-testid="unlock-modal"] [role="alert"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('switches workspaces, displays imported workspace banner, and deletes non-default workspace after confirmation', async () => {
    const workspacesList = [
      { id: 'default', name: 'Mi espacio local', is_default: true, is_active: false, server_count: 1, annotation_count: 2 },
      {
        id: 'ws-ana',
        name: 'Paquete de Ana',
        is_default: false,
        is_active: true,
        source_author: 'ana',
        source_exported_at: '2026-12-03T10:00:00Z',
        server_count: 2,
        annotation_count: 5,
      },
    ]
    const switchWorkspace = vi.fn().mockResolvedValue(workspacesList[0])
    const deleteWorkspace = vi.fn().mockResolvedValue(undefined)
    setApiOverride(
      createMockApi({
        getAppStatus: vi.fn().mockResolvedValue({
          disclaimer_accepted: true,
          disclaimer_accepted_at: '2026-12-01T00:00:00Z',
          passphrase_enabled: false,
          vault_unlocked: true,
          active_workspace_id: 'ws-ana',
          active_workspace_name: 'Paquete de Ana',
        }),
        listWorkspaces: vi.fn().mockResolvedValue(workspacesList),
        switchWorkspace,
        deleteWorkspace,
      })
    )

    const wrapper = mount(App)
    await flushPromises()

    const banner = wrapper.find('[data-testid="imported-workspace-banner"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('Paquete de Ana')
    expect(banner.text()).toContain('ana')

    // ConfirmDialog is required before deleting an imported workspace.
    await wrapper.find('[data-testid="workspace-delete-btn"]').trigger('click')
    await flushPromises()
    expect(deleteWorkspace).not.toHaveBeenCalled()
    await wrapper.find('[data-testid="workspace-delete-confirm-btn"]').trigger('click')
    await flushPromises()
    expect(deleteWorkspace).toHaveBeenCalledWith('ws-ana')

    await wrapper.find('[data-testid="return-default-workspace-btn"]').trigger('click')
    await flushPromises()
    expect(switchWorkspace).toHaveBeenCalledWith('default')
    wrapper.unmount()
  })

  it('displays Inkun Software commercial EULA notice in DisclaimerModal, IT Policy badge in SidebarNav, and active policy details in AboutModal', async () => {
    const getAppStatus = vi.fn().mockResolvedValue({
      disclaimer_accepted: false,
      disclaimer_accepted_at: '',
      eula_version: '2026-12-inkun-v1',
      passphrase_enabled: false,
      vault_unlocked: true,
      app_version: '2.2.0-dev',
      enterprise_policy: {
        active: true,
        source: 'registry+file',
        organization_name: 'Banco Central Demo',
        block_amber_override: true,
        disable_adhoc_queries: true,
        require_ticket_for_amber: true,
        require_tls_strict: true,
        disable_remote_ai: false,
        enforce_host_redaction: true,
        warning: '',
      },
    })
    setApiOverride(createMockApi({ getAppStatus }))

    const wrapper = mount(App, { attachTo: document.body })
    await flushPromises()

    const disclaimer = wrapper.find('[data-testid="disclaimer-modal"]')
    expect(disclaimer.exists()).toBe(true)
    expect(disclaimer.text()).toContain('Inkun Software')
    expect(disclaimer.text()).toContain('EULA')
    expect(disclaimer.text()).toContain('tejonmap_ro')
    expect(disclaimer.text()).toContain('SHA-256')

    const policyBadge = wrapper.find('[data-testid="sidebar-enterprise-policy-badge"]')
    expect(policyBadge.exists()).toBe(true)
    expect(policyBadge.text()).toContain('Política TI')

    await wrapper.find('[data-testid="nav-about-btn"]').trigger('click')
    await flushPromises()

    const policyBlock = wrapper.find('[data-testid="about-enterprise-policy"]')
    expect(policyBlock.exists()).toBe(true)
    expect(policyBlock.text()).toContain('Banco Central Demo')
    expect(policyBlock.text()).toContain('Política TI')

    wrapper.unmount()
  })

  it('shows sidebar update badge after silent startup check and opens UpdateModal with current version', async () => {
    setApiOverride(
      createMockApi({
        getAppStatus: vi.fn().mockResolvedValue({
          disclaimer_accepted: true,
          disclaimer_accepted_at: '2026-12-01T00:00:00Z',
          passphrase_enabled: false,
          vault_unlocked: true,
          app_version: '2.4.0',
        }),
        getUpdateSettings: vi.fn().mockResolvedValue({
          auto_check_updates: true,
          blocked_by_policy: false,
          current_version: '2.4.0',
          install_mode: 'installed',
          repo_url: 'https://github.com/MscottB/TejonMap/releases',
        }),
        checkForUpdates: vi.fn().mockResolvedValue({
          current_version: '2.4.0',
          latest_version: '2.5.0',
          update_available: true,
          release_notes: '- Novedad de prueba.',
          release_url: 'https://github.com/MscottB/TejonMap/releases/tag/v2.5.0',
          published_at: '2026-12-08T00:00:00Z',
          installer_name: 'TejonMap-2.5.0-windows-amd64-setup.exe',
          installer_size: 25_000_000,
          install_mode: 'installed',
          checked_at: '2026-12-08T00:01:00Z',
        }),
      })
    )

    const wrapper = mount(App, { attachTo: document.body })
    await flushPromises()

    const badge = wrapper.find('[data-testid="nav-updates-badge"]')
    expect(badge.exists()).toBe(true)
    expect(badge.text()).toContain('v2.5.0')

    await wrapper.find('[data-testid="nav-updates"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="update-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="update-current-version"]').text()).toContain('v2.4.0')
    expect(wrapper.find('[data-testid="update-latest-version"]').text()).toContain('v2.5.0')

    wrapper.unmount()
  })

  it('F18 intercepts workspace switch via unsaved guard before calling switchWorkspace', async () => {
    const switchWorkspace = vi.fn().mockResolvedValue(undefined)
    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      getAppStatus: vi.fn().mockResolvedValue({
        disclaimer_accepted: true,
        disclaimer_accepted_at: '2026-12-01T00:00:00Z',
        passphrase_enabled: false,
        vault_unlocked: true,
        active_workspace_id: 'default',
      }),
      listWorkspaces: vi.fn().mockResolvedValue([
        { id: 'default', name: 'Principal', is_active: true, server_count: 0, annotation_count: 0 },
        { id: 'ws-2', name: 'Secundario', is_active: false, server_count: 0, annotation_count: 0 },
      ]),
      switchWorkspace,
    } as TejonApi)

    const wrapper = mount(App)
    await flushPromises()

    const appStore = useAppStore()
    let pendingProceed: (() => void | Promise<void>) | null = null
    const guard = vi.fn((proceed: () => void | Promise<void>) => {
      appStore.setActiveTab('logbook')
      pendingProceed = proceed
      return true
    })
    appStore.registerUnsavedGuard('logbook', guard)

    const sidebar = wrapper.findComponent({ name: 'SidebarNav' })
    sidebar.vm.$emit('switch-workspace', 'ws-2')
    await flushPromises()

    expect(guard).toHaveBeenCalledTimes(1)
    expect(switchWorkspace).not.toHaveBeenCalled()
    expect(appStore.activeTab).toBe('logbook')

    expect(pendingProceed).not.toBeNull()
    await pendingProceed!()
    await flushPromises()
    expect(switchWorkspace).toHaveBeenCalledWith('ws-2')

    appStore.unregisterUnsavedGuard('logbook')
    wrapper.unmount()
  })

  it('F20 renders disable passphrase warning/subtitle and unifies Frase maestra in ES', async () => {
    const wrapper = mount(App)
    const appStore = useAppStore()
    await flushPromises()

    appStore.vaultModalMode = 'disable'
    await flushPromises()

    const modal = wrapper.get('[data-testid="unlock-modal"]')
    expect(modal.find('[data-testid="passphrase-disable-warning"]').exists()).toBe(true)
    expect(modal.text()).toContain('Administrador de Credenciales')
    expect(modal.text()).toContain('DPAPI')
    expect(modal.text().toLowerCase()).not.toContain('ingresa tu frase maestra para acceder')
    expect(modal.text().toLowerCase()).not.toContain('ingresa tu contraseña maestra para acceder')

    appStore.vaultModalMode = 'setup'
    await flushPromises()
    expect(wrapper.get('[data-testid="unlock-modal"]').text().toLowerCase()).not.toContain('contraseña maestra')
    expect(wrapper.get('[data-testid="unlock-modal"]').text().toLowerCase()).toContain('frase maestra')

    wrapper.unmount()
  })

  it('keeps main content container min-w-0 and overflow-x-hidden to prevent horizontal shell cutoff', async () => {
    const wrapper = mount(App)
    await flushPromises()

    const main = wrapper.get('main')
    expect(main.classes()).toContain('min-w-0')
    expect(main.classes()).toContain('overflow-x-hidden')

    wrapper.unmount()
  })
})
