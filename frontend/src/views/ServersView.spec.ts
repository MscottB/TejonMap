import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from '../App.vue'
import AISettingsModal from '../components/AISettingsModal.vue'
import BundleModal from '../components/BundleModal.vue'
import SidebarNav from '../components/SidebarNav.vue'
import { useContextBasketStore } from '../stores/contextBasket'
import ServersView from './ServersView.vue'
import {
  resetApiOverride,
  setApiOverride,
  type ImportPreview,
  type ScanDoneEvent,
  type ScanProgressEvent,
  type ScanWarningEvent,
  type ServerView,
  type TLSMode,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function makeServer(overrides: Partial<ServerView> = {}): ServerView {
  return {
    id: 'srv-1',
    name: 'Prod SQL 01',
    engine: 'mssql',
    engine_version: 'Microsoft SQL Server 2019 (RTM)',
    engine_major_version: 15,
    engine_edition: 'Standard Edition',
    host: '10.0.0.10',
    port: 1433,
    instance_name: '',
    default_db: 'master',
    auth_mode: 'sql',
    username: 'tejon_ro',
    tls_mode: 'legacy_tls10',
    trust_server_cert: true,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    last_audit_status: 'amber',
    last_audit_json: JSON.stringify({
      status: 'amber',
      engine_version: 'Microsoft SQL Server 2019 (RTM)',
      engine_major_version: 15,
      engine_edition: 'Standard Edition',
      issues: [
        {
          code: 'EXCESSIVE_PRIVS',
          severity: 'amber',
          message: 'La cuenta tiene rol sysadmin',
          detail: 'Se recomienda usar un login mínimo de solo lectura.',
        },
      ],
      warnings: ['Cuenta con privilegios elevados'],
      recommended_ro_script: 'CREATE LOGIN [tejon_ro] WITH PASSWORD = ...; GRANT VIEW ANY DEFINITION TO [tejon_ro];',
    }),
    last_scanned_at: '',
    database_count: 0,
    scanning: false,
    ...overrides,
  }
}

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
    saveServer: vi.fn().mockImplementation(async (req) => makeServer({ ...req, ro_override_allowed: req.ro_override_allowed })),
    deleteServer: vi.fn().mockResolvedValue(undefined),
    testConnectionDraft: vi.fn().mockResolvedValue({
      status: 'green',
      engine_version: 'Microsoft SQL Server 2022',
      engine_major_version: 16,
      engine_edition: 'Developer Edition',
      issues: [],
      warnings: [],
      recommended_ro_script: 'GRANT VIEW ANY DEFINITION TO [tejon_ro];',
    }),
    testAndAuditServer: vi.fn().mockResolvedValue({
      status: 'green',
      engine_version: 'PostgreSQL 15.4',
      engine_major_version: 15,
      engine_edition: 'Community',
      issues: [],
      warnings: [],
      recommended_ro_script: 'GRANT pg_read_all_stats TO tejon_ro;',
    }),
    getReadOnlyScript: vi.fn().mockResolvedValue('GRANT VIEW ANY DEFINITION TO [tejon_ro];'),
    startScan: vi.fn().mockResolvedValue('scan-1'),
    cancelScan: vi.fn().mockResolvedValue(undefined),
    getAIConfig: vi.fn().mockResolvedValue({
      enabled: false,
      provider_id: 'default',
      base_url: 'https://api.openai.com/v1',
      model: 'gpt-4o-mini',
      has_api_key: false,
    }),
    saveAIConfig: vi.fn().mockResolvedValue(undefined),
    selectBundleFile: vi.fn().mockResolvedValue('C:/tmp/team.tejonmap'),
    exportTeamBundle: vi.fn().mockResolvedValue('C:/tmp/team.tejonmap'),
    previewTeamBundle: vi.fn().mockResolvedValue({
      status: 'ready_to_merge',
      bundle_id: 'b-1',
      exported_at: '2026-12-01T00:00:00Z',
      exported_by: 'alice',
      content_sha256: 'abc123',
      diff_summary: {
        servers_added: 1,
        servers_updated: 0,
        objects_added: 5,
        objects_updated: 0,
        routines_added: 2,
        routines_updated: 0,
        annotations_added: 1,
        annotations_updated: 0,
        manual_links_added: 0,
        presets_added: 0,
      },
    }),
    importTeamBundle: vi.fn().mockResolvedValue({
      switched_workspace: false,
      preview: {
        status: 'ready_to_merge',
        bundle_id: 'b-1',
        exported_at: '2026-12-01T00:00:00Z',
        exported_by: 'alice',
        content_sha256: 'abc123',
        diff_summary: {
          servers_added: 1,
          servers_updated: 0,
          objects_added: 5,
          objects_updated: 0,
          routines_added: 2,
          routines_updated: 0,
          annotations_added: 1,
          annotations_updated: 0,
          manual_links_added: 0,
          presets_added: 0,
        },
      },
    }),
    eventsOn: vi.fn().mockReturnValue(() => {}),
    ...overrides,
  }
}

describe('Task 10: ServersView, SidebarNav, and BundleModal', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('disables Escanear on amber audit until AMBER responsibility gate is completed, enforces never-green AMBER card, and allows revoking via revokeAmberOverride', async () => {
    const amberServer = makeServer({
      last_audit_status: 'amber',
      ro_override_allowed: false,
    })
    const grantedServer = makeServer({
      ...amberServer,
      ro_override_allowed: true,
      ro_override_mode: 'single_scan',
      ro_override_expires_at: '2026-12-05T12:00:00Z',
      ro_override_reason: 'Escaneo temporal de inventario autorizado',
      ro_override_ticket: 'CHG-901',
      ro_override_actor: 'CORP\\dba',
      ro_override_accepted_at: '2026-12-04T12:00:00Z',
      ro_override_audit_codes: ['EXCESSIVE_PRIVS|La cuenta tiene rol sysadmin'],
      ro_override_expired: false,
    })
    const revokedServer = makeServer({
      ...amberServer,
      ro_override_allowed: false,
    })
    const grantAmberOverride = vi.fn().mockResolvedValue(grantedServer)
    const revokeAmberOverride = vi.fn().mockResolvedValue(revokedServer)
    const saveServer = vi.fn()
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([amberServer]),
        grantAmberOverride,
        revokeAmberOverride,
        saveServer,
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    const scanBtn = wrapper.find('[data-testid="scan-btn-srv-1"]')
    expect(scanBtn.exists()).toBe(true)
    expect((scanBtn.element as HTMLButtonElement).disabled).toBe(true)
    expect(wrapper.text()).toContain('GRANT VIEW ANY DEFINITION')

    const requestBtn = wrapper.find('[data-testid="request-amber-override-srv-1"]')
    expect(requestBtn.exists()).toBe(true)
    await requestBtn.trigger('click')
    await flushPromises()

    expect(saveServer).not.toHaveBeenCalled()
    expect(grantAmberOverride).not.toHaveBeenCalled()
    const amberConfirmModal = wrapper.find('[data-testid="amber-override-confirm-modal"]')
    expect(amberConfirmModal.exists()).toBe(true)
    expect(amberConfirmModal.text()).toContain('EXCESSIVE_PRIVS')
    const copyScriptBtn = amberConfirmModal.find('[data-testid="amber-copy-ro-script-btn"]')
    expect(copyScriptBtn.exists()).toBe(true)
    const writeTextMock = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: writeTextMock },
    })
    await copyScriptBtn.trigger('click')
    await flushPromises()
    expect(writeTextMock).toHaveBeenCalledWith(expect.stringContaining('GRANT VIEW ANY DEFINITION'))
    expect((amberConfirmModal.find('[data-testid="amber-duration-single_scan"]').element as HTMLInputElement).checked).toBe(true)

    const confirmBtn = wrapper.find('[data-testid="confirm-amber-override-btn"]')
    expect((confirmBtn.element as HTMLButtonElement).disabled).toBe(true)

    // Short reason (< 8 chars) or mismatched name keeps confirm disabled
    await amberConfirmModal.find('[data-testid="amber-confirm-name-input"]').setValue('Prod SQL 01')
    await amberConfirmModal.find('[data-testid="amber-responsibility-checkbox"]').setValue(true)
    await amberConfirmModal.find('[data-testid="amber-reason-input"]').setValue('corto')
    await flushPromises()
    expect((confirmBtn.element as HTMLButtonElement).disabled).toBe(true)

    // Valid reason >= 8 chars enables confirm
    await amberConfirmModal.find('[data-testid="amber-reason-input"]').setValue('Escaneo temporal de inventario autorizado')
    await amberConfirmModal.find('[data-testid="amber-ticket-input"]').setValue('CHG-901')
    await flushPromises()
    expect((confirmBtn.element as HTMLButtonElement).disabled).toBe(false)

    await confirmBtn.trigger('click')
    await flushPromises()

    expect(grantAmberOverride).toHaveBeenCalledWith({
      server_id: 'srv-1',
      confirm_server_name: 'Prod SQL 01',
      duration_mode: 'single_scan',
      reason: 'Escaneo temporal de inventario autorizado',
      ticket_id: 'CHG-901',
      responsibility_accepted: true,
    })
    expect(saveServer).not.toHaveBeenCalled()
    expect((wrapper.find('[data-testid="scan-btn-srv-1"]').element as HTMLButtonElement).disabled).toBe(false)

    // Active AMBER override card MUST NOT render green classes, and must display full responsibility metadata
    const amberBadge = wrapper.find('[data-testid="amber-override-badge-srv-1"]')
    expect(amberBadge.exists()).toBe(true)
    expect(amberBadge.text()).toContain('Solo catálogo · Excepción temporal')
    expect(amberBadge.classes().some((c) => c.includes('emerald'))).toBe(false)
    expect(amberBadge.classes().some((c) => c.includes('amber'))).toBe(true)

    const callout = wrapper.find('[data-testid="approval-callout-srv-1"]')
    expect(callout.classes().some((c) => c.includes('emerald'))).toBe(false)
    expect(callout.text()).toContain('CORP\\dba')
    expect(callout.text()).toContain('CHG-901')
    expect(callout.text()).toContain('ad-hoc')

    const revokeBtn = wrapper.find('[data-testid="revoke-amber-override-srv-1"]')
    expect(revokeBtn.exists()).toBe(true)
    await revokeBtn.trigger('click')
    await flushPromises()
    expect(revokeAmberOverride).toHaveBeenCalledWith('srv-1')
    expect((wrapper.find('[data-testid="scan-btn-srv-1"]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it('renders detected engine version/edition badge and legacy_tls10 badge visibly on server cards', async () => {
    const legacyServer = makeServer({
      engine_version: 'Microsoft SQL Server 2019 (RTM)',
      engine_edition: 'Standard Edition',
      tls_mode: 'legacy_tls10',
    })
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([legacyServer]),
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    const versionBadge = wrapper.find('[data-testid="version-badge-srv-1"]')
    const tlsBadge = wrapper.find('[data-testid="legacy-tls-badge-srv-1"]')
    expect(versionBadge.exists()).toBe(true)
    expect(versionBadge.text()).toContain('2019')
    expect(versionBadge.text()).toContain('Standard Edition')
    expect(tlsBadge.exists()).toBe(true)
    expect(tlsBadge.text()).toContain('legacy_tls10')
  })

  it('renders Escudo Solo Lectura: ACTIVO permanently in SidebarNav', () => {
    const wrapper = mount(SidebarNav, {
      props: {
        activeTab: 'servers',
        vaultUnlocked: true,
        passphraseEnabled: false,
      },
    })
    expect(wrapper.text()).toContain('Escudo Solo Lectura: ACTIVO')
  })

  it('renders blocking alert in BundleModal when preview status is downgrade_blocked or no_changes', async () => {
    const downgradePreview: ImportPreview = {
      status: 'downgrade_blocked',
      bundle_id: 'b-old',
      exported_at: '2026-11-01T00:00:00Z',
      exported_by: 'bob',
      content_sha256: 'hash-old',
      blocked_reason: '1 downgrade conflict(s) detected',
      conflicts: [
        {
          entity_kind: 'server',
          target_key: 'srv-1',
          local_timestamp: '2026-12-01T10:00:00Z',
          bundle_timestamp: '2026-11-01T10:00:00Z',
          reason: 'bundle scan timestamp is older than local scan timestamp',
        },
      ],
      diff_summary: {
        servers_added: 0,
        servers_updated: 1,
        objects_added: 0,
        objects_updated: 0,
        routines_added: 0,
        routines_updated: 0,
        annotations_added: 0,
        annotations_updated: 0,
        manual_links_added: 0,
        presets_added: 0,
      },
    }

    const noChangesPreview: ImportPreview = {
      status: 'no_changes',
      bundle_id: 'b-same',
      exported_at: '2026-12-01T00:00:00Z',
      exported_by: 'bob',
      content_sha256: 'hash-same',
      diff_summary: {
        servers_added: 0,
        servers_updated: 0,
        objects_added: 0,
        objects_updated: 0,
        routines_added: 0,
        routines_updated: 0,
        annotations_added: 0,
        annotations_updated: 0,
        manual_links_added: 0,
        presets_added: 0,
      },
    }

    const selectBundleFile = vi.fn().mockResolvedValue('C:/tmp/old.tejonmap')
    const exportTeamBundle = vi.fn().mockResolvedValue('C:/tmp/exported.tejonmap')
    const previewFn = vi
      .fn()
      .mockResolvedValueOnce(downgradePreview)
      .mockResolvedValueOnce(noChangesPreview)

    setApiOverride(createMockApi({ selectBundleFile, exportTeamBundle, previewTeamBundle: previewFn }))

    const wrapper = mount(BundleModal, {
      props: { open: true },
    })

    await wrapper.find('[data-testid="bundle-export-passphrase"]').setValue('strong-secret-pass')
    await wrapper.find('[data-testid="bundle-export-passphrase-confirm"]').setValue('strong-secret-pass')
    await wrapper.find('[data-testid="bundle-modal"] form').trigger('submit.prevent')
    await flushPromises()
    expect(exportTeamBundle).toHaveBeenCalledWith(expect.objectContaining({ passphrase: 'strong-secret-pass' }))
    expect(wrapper.text()).toContain('C:/tmp/exported.tejonmap')

    await wrapper.find('[data-testid="bundle-tab-import"]').trigger('click')
    await wrapper.find('[data-testid="select-bundle-file-btn"]').trigger('click')
    await flushPromises()
    expect(selectBundleFile).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="bundle-selected-file"]').text()).toContain('old.tejonmap')
    await wrapper.find('[data-testid="bundle-import-passphrase"]').setValue('strong-secret-pass')
    await wrapper.find('[data-testid="bundle-preview-btn"]').trigger('click')
    await flushPromises()

    const blockAlert = wrapper.find('[data-testid="bundle-blocking-alert"]')
    expect(blockAlert.exists()).toBe(true)
    expect(blockAlert.text()).toContain('downgrade')
    expect((wrapper.find('[data-testid="bundle-apply-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    await wrapper.find('[data-testid="bundle-preview-btn"]').trigger('click')
    await flushPromises()

    const noChangeAlert = wrapper.find('[data-testid="bundle-blocking-alert"]')
    expect(noChangeAlert.exists()).toBe(true)
    expect(noChangeAlert.text()).toContain('no_changes')
    expect((wrapper.find('[data-testid="bundle-apply-btn"]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it('requires accepting first-run AS-IS disclaimer and unlocking vault when passphrase is enabled', async () => {
    const acceptDisclaimer = vi.fn().mockResolvedValue(undefined)
    const unlockVault = vi.fn().mockResolvedValue(undefined)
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

    setApiOverride(createMockApi({ getAppStatus, acceptDisclaimer, unlockVault }))

    const wrapper = mount(App)
    await flushPromises()

    expect(wrapper.find('[data-testid="disclaimer-modal"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="disclaimer-accept-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    await wrapper.find('[data-testid="disclaimer-checkbox"]').setValue(true)
    await wrapper.find('[data-testid="disclaimer-accept-btn"]').trigger('click')
    await flushPromises()

    expect(acceptDisclaimer).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="disclaimer-modal"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="unlock-modal"]').exists()).toBe(true)

    await wrapper.find('[data-testid="vault-passphrase-input"]').setValue('secret-pass')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(unlockVault).toHaveBeenCalledWith('secret-pass')
    expect(wrapper.find('[data-testid="unlock-modal"]').exists()).toBe(false)
  })

  it('tracks live scan progress and allows cancelling an active scan', async () => {
    const srv = makeServer({ last_audit_status: 'green', scanning: false })
    const handlers: { progress: ((evt: ScanProgressEvent) => void) | null } = { progress: null }
    const startScan = vi.fn().mockResolvedValue('run-1')
    const cancelScan = vi.fn().mockResolvedValue(undefined)

    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([srv]),
        startScan,
        cancelScan,
        eventsOn: vi.fn().mockImplementation((eventName, cb) => {
          if (eventName === 'scan:progress') {
            handlers.progress = cb as (evt: ScanProgressEvent) => void
          }
          return () => {}
        }),
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    await wrapper.find('[data-testid="scan-btn-srv-1"]').trigger('click')
    await flushPromises()
    expect(startScan).toHaveBeenCalledWith('srv-1', '')

    handlers.progress?.({
      scan_run_id: 'run-1',
      server_id: 'srv-1',
      phase: 'database',
      database: 'ERP',
      current: 1,
      total: 2,
      percent: 55,
      message: 'Escaneando ERP (1/2)',
    })
    await flushPromises()

    expect(wrapper.text()).toContain('Escaneando ERP (1/2)')
    expect(wrapper.text()).toContain('55%')

    const cancelBtn = wrapper.find('[data-testid="cancel-btn-srv-1"]')
    expect(cancelBtn.exists()).toBe(true)
    await cancelBtn.trigger('click')
    expect(cancelScan).toHaveBeenCalledWith('srv-1')
  })

  it('loads and saves BYOK AI provider settings without exposing raw stored keys', async () => {
    const saveAIConfig = vi.fn().mockResolvedValue(undefined)
    setApiOverride(
      createMockApi({
        getAIConfig: vi.fn().mockResolvedValue({
          enabled: true,
          provider_id: 'openai',
          base_url: 'https://api.openai.com/v1',
          model: 'gpt-4o-mini',
          has_api_key: true,
        }),
        saveAIConfig,
      })
    )

    const wrapper = mount(AISettingsModal, {
      props: { open: true },
    })
    await flushPromises()

    expect((wrapper.find('[data-testid="ai-apikey-input"]').element as HTMLInputElement).value).toBe('')
    await wrapper.find('[data-testid="ai-model-input"]').setValue('gpt-4.1-mini')
    await wrapper.find('[data-testid="ai-apikey-input"]').setValue('sk-new-secret')
    await wrapper.find('form').trigger('submit.prevent')
    await flushPromises()

    expect(saveAIConfig).toHaveBeenCalledWith(
      expect.objectContaining({
        enabled: true,
        provider_id: 'openai',
        model: 'gpt-4.1-mini',
      }),
      'sk-new-secret'
    )
  })

  it('normalizes default provider_id to openai in AISettingsModal', async () => {
    setApiOverride(
      createMockApi({
        getAIConfig: vi.fn().mockResolvedValue({
          enabled: false,
          provider_id: 'default',
          base_url: '',
          model: '',
          has_api_key: false,
        }),
      })
    )

    const wrapper = mount(AISettingsModal, {
      props: { open: true },
    })
    await flushPromises()

    expect((wrapper.find('[data-testid="ai-provider-select"]').element as HTMLSelectElement).value).toBe('openai')
  })

  it('refreshes servers on startScan failure and displays scan error_message when failed', async () => {
    const initialServer = makeServer({ last_audit_status: '', ro_override_allowed: false, last_audit_json: '' })
    const amberServer = makeServer({ last_audit_status: 'amber', ro_override_allowed: false })
    const listServers = vi
      .fn()
      .mockResolvedValue([amberServer])
      .mockResolvedValueOnce([initialServer])
      .mockResolvedValueOnce([amberServer])
    const startScan = vi.fn().mockRejectedValue(new Error('scan blocked by pre-flight audit: amber'))
    const handlers: {
      done: ((evt: { scan_run_id: string; server_id: string; status: string; error_message?: string; db_count: number; object_count: number; routine_count: number }) => void) | null
    } = { done: null }

    setApiOverride(
      createMockApi({
        listServers,
        startScan,
        eventsOn: vi.fn().mockImplementation((eventName, cb) => {
          if (eventName === 'scan:done') {
            handlers.done = cb as typeof handlers.done
          }
          return () => {}
        }),
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    await wrapper.find('[data-testid="scan-btn-srv-1"]').trigger('click')
    await flushPromises()

    expect(listServers).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).toContain('Semáforo: ÁMBAR')
    expect(wrapper.text()).toContain('GRANT VIEW ANY DEFINITION')

    handlers.done?.({
      scan_run_id: 'run-err',
      server_id: 'srv-1',
      status: 'failed',
      error_message: 'connection lost mid-scan',
      db_count: 0,
      object_count: 0,
      routine_count: 0,
    })
    await flushPromises()

    expect(wrapper.text()).toContain('connection lost mid-scan')
  })

  it('allows partial scan on red audit, submits port 0 for named MSSQL instances without :0 display, and clears stale audit cache on reset', async () => {
    const redServer = makeServer({
      id: 'srv-red',
      name: 'SQL-RED',
      host: '10.0.0.25',
      port: 0,
      instance_name: 'SQLEXPRESS',
      last_audit_status: 'red',
      last_audit_json: JSON.stringify({
        status: 'red',
        engine_version: 'Microsoft SQL Server 2019',
        engine_major_version: 15,
        engine_edition: 'Express Edition',
        issues: [
          {
            code: 'MISSING_VIEW_SERVER_STATE',
            severity: 'red',
            message: 'Missing VIEW SERVER STATE',
            detail: 'Required for sessions',
          },
        ],
        warnings: [],
        recommended_ro_script: 'GRANT VIEW SERVER STATE TO [tejon_ro];',
      }),
    })
    const startScan = vi.fn().mockResolvedValue('run-red')
    const saveServer = vi.fn().mockImplementation(async (req) =>
      makeServer({
        ...req,
        id: req.id || 'srv-new',
        last_audit_status: '',
        last_audit_json: '',
        engine_version: '',
        engine_edition: '',
      })
    )

    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([redServer]),
        startScan,
        saveServer,
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    // Named instance with port 0 must not display ":0"
    expect(wrapper.text()).toContain('10.0.0.25')
    expect(wrapper.text()).not.toContain('10.0.0.25:0')
    expect(wrapper.text()).toContain('Instancia: SQLEXPRESS')

    // Red audit shows partial scan notice and keeps Escanear enabled
    expect(wrapper.text()).toContain('escaneo parcial disponible — algunos bloques quedarán incompletos')
    const scanBtn = wrapper.find('[data-testid="scan-btn-srv-red"]')
    expect((scanBtn.element as HTMLButtonElement).disabled).toBe(false)
    await scanBtn.trigger('click')
    await flushPromises()
    expect(startScan).toHaveBeenCalledWith('srv-red', '')

    // Creating a named MSSQL instance sets port=0 automatically and clears any stale cache on reset
    await wrapper.find('[data-testid="add-server-btn"]').trigger('click')
    await wrapper.find('[data-testid="server-name-input"]').setValue('SQL-NAMED')
    await wrapper.find('[data-testid="server-host-input"]').setValue('10.0.0.30')
    await wrapper.find('[data-testid="server-instance-input"]').setValue('SQLEXPRESS')
    await flushPromises()

    expect((wrapper.find('[data-testid="server-port-input"]').element as HTMLInputElement).value).toBe('0')
    await wrapper.find('[data-testid="server-form-modal"] form').trigger('submit.prevent')
    await flushPromises()

    expect(saveServer).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'SQL-NAMED',
        host: '10.0.0.30',
        instance_name: 'SQLEXPRESS',
        port: 0,
      })
    )

    // Editing srv-red to reset its audit must clear cached audit panel
    const { useServersStore } = await import('../stores/servers')
    const store = useServersStore()
    await store.saveServer({
      id: 'srv-red',
      name: 'SQL-RED',
      engine: 'mssql',
      host: '10.0.0.99',
      port: 0,
      instance_name: 'SQLEXPRESS',
      default_db: 'master',
      auth_mode: 'sql',
      username: 'tejon_ro',
      password: '',
      tls_mode: 'true',
      trust_server_cert: true,
      save_password: true,
      ro_override_allowed: false,
    })
    await flushPromises()
    expect(store.auditReports['srv-red']).toBeUndefined()
    expect(store.roScripts['srv-red']).toBeUndefined()
  })

  it('requires explicit confirmation before deleting a server', async () => {
    const srv = makeServer({ id: 'srv-del', name: 'SQL-TO-DELETE' })
    const deleteServer = vi.fn().mockResolvedValue(undefined)
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([srv]),
        deleteServer,
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    await wrapper.find('[data-testid="delete-btn-srv-del"]').trigger('click')
    await flushPromises()

    expect(deleteServer).not.toHaveBeenCalled()
    const modal = wrapper.find('[data-testid="delete-server-modal"]')
    expect(modal.exists()).toBe(true)
    expect(modal.text()).toContain('SQL-TO-DELETE')
    expect(modal.text()).toContain('cascada')

    await wrapper.find('[data-testid="cancel-delete-server-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="delete-server-modal"]').exists()).toBe(false)
    expect(deleteServer).not.toHaveBeenCalled()

    await wrapper.find('[data-testid="delete-btn-srv-del"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="confirm-delete-server-btn"]').trigger('click')
    await flushPromises()

    expect(deleteServer).toHaveBeenCalledWith('srv-del')
    expect(wrapper.find('[data-testid="delete-server-modal"]').exists()).toBe(false)
  })

  it('supports draft connection testing in ServerFormModal, displays last_scanned_at, warnings, + Contexto IA, and Escape on delete modal', async () => {
    const srvNeverScanned = makeServer({
      id: 'srv-1',
      name: 'SQL-01',
      last_scanned_at: '',
    })
    const srvScanned = makeServer({
      id: 'srv-2',
      name: 'PG-02',
      engine: 'postgres',
      last_scanned_at: '2026-12-01T14:30:00Z',
      last_audit_status: 'green',
      last_audit_json: JSON.stringify({
        status: 'green',
        engine_version: 'PostgreSQL 16.2',
        engine_major_version: 16,
        engine_edition: 'Community',
        issues: [],
        warnings: ['Extensión dblink no detectada'],
        recommended_ro_script: '',
      }),
    })
    const testConnectionDraft = vi.fn().mockResolvedValue({
      status: 'amber',
      engine_version: 'Microsoft SQL Server 2022',
      engine_major_version: 16,
      engine_edition: 'Standard Edition',
      issues: [{ code: 'EXCESSIVE_ROLE', severity: 'amber', message: 'db_owner detectado', detail: '' }],
      warnings: ['TLS autofirmado'],
      recommended_ro_script: '',
    })
    const saveServer = vi.fn()

    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([srvNeverScanned, srvScanned]),
        testConnectionDraft,
        saveServer,
      })
    )

    const wrapper = mount(ServersView, { attachTo: document.body })
    const basket = useContextBasketStore()
    await flushPromises()

    // last_scanned_at formatting
    expect(wrapper.find('[data-testid="last-scanned-srv-1"]').text()).toBe('Sin escaneos')
    expect(wrapper.find('[data-testid="last-scanned-srv-2"]').text()).toContain('Último escaneo:')

    // AuditResultPanel warnings
    const warningLists = wrapper.findAll('[data-testid="audit-warnings-list"]')
    expect(warningLists.length).toBeGreaterThanOrEqual(2)
    expect(wrapper.text()).toContain('Cuenta con privilegios elevados')
    expect(wrapper.text()).toContain('Extensión dblink no detectada')

    // + Contexto IA button adds server to basket
    await wrapper.find('[data-testid="add-server-basket-srv-1"]').trigger('click')
    await flushPromises()
    expect(basket.serverIds).toEqual(['srv-1'])
    expect(basket.labelFor('srv-1')).toBe('SQL-01')

    // ServerFormModal Probar conexión calls testConnectionDraft without saving
    await wrapper.find('[data-testid="add-server-btn"]').trigger('click')
    await wrapper.find('[data-testid="server-name-input"]').setValue('SQL-DRAFT')
    await wrapper.find('[data-testid="server-host-input"]').setValue('10.10.10.10')
    await wrapper.find('[data-testid="test-connection-btn"]').trigger('click')
    await flushPromises()

    expect(testConnectionDraft).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'SQL-DRAFT',
        host: '10.10.10.10',
      })
    )
    expect(saveServer).not.toHaveBeenCalled()
    const draftRes = wrapper.find('[data-testid="test-connection-result"]')
    expect(draftRes.exists()).toBe(true)
    expect(draftRes.text()).toContain('Semáforo: ÁMBAR')
    expect(draftRes.text()).toContain('db_owner detectado')
    expect(draftRes.text()).toContain('TLS autofirmado')

    // Close form modal with Escape, then open delete modal and close it with Escape
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[data-testid="server-form-modal"]').exists()).toBe(false)

    await wrapper.find('[data-testid="delete-btn-srv-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="delete-server-modal"]').exists()).toBe(true)

    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    expect(wrapper.find('[data-testid="delete-server-modal"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('filters multi-server list by status/search, shows approval badge, and toggles Expand All disclosure', async () => {
    const srvGreen = makeServer({
      id: 'srv-green',
      name: 'PG-Prod',
      engine: 'postgres',
      host: '10.0.1.10',
      last_audit_status: 'green',
      last_audit_json: JSON.stringify({ status: 'green', issues: [], warnings: [], recommended_ro_script: 'GRANT pg_read_all_stats TO tejonmap_ro;' }),
    })
    const srvAmber = makeServer({
      id: 'srv-amber',
      name: 'SQL-Admin',
      engine: 'mssql',
      host: '10.0.1.20',
      last_audit_status: 'amber',
      ro_override_allowed: false,
    })
    const srvRed = makeServer({
      id: 'srv-red',
      name: 'PG-Limited',
      engine: 'postgres',
      host: '10.0.1.30',
      last_audit_status: 'red',
      last_audit_json: JSON.stringify({ status: 'red', issues: [], warnings: [], recommended_ro_script: '' }),
    })

    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([srvGreen, srvAmber, srvRed]),
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    expect(wrapper.find('[data-testid="servers-toolbar"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="servers-filter-all"]').text()).toContain('(3)')
    expect(wrapper.find('[data-testid="servers-filter-amber"]').text()).toContain('(1)')
    expect(wrapper.find('[data-testid="approval-required-badge-srv-amber"]').exists()).toBe(true)

    // Filter by amber -> only SQL-Admin visible
    await wrapper.find('[data-testid="servers-filter-amber"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="server-card-srv-amber"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="server-card-srv-green"]').exists()).toBe(false)

    // Clear back to all and search by host/name
    await wrapper.find('[data-testid="servers-filter-all"]').trigger('click')
    await wrapper.find('[data-testid="servers-search-input"]').setValue('PG-Limited')
    await flushPromises()
    expect(wrapper.find('[data-testid="server-card-srv-red"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="server-card-srv-amber"]').exists()).toBe(false)

    await wrapper.find('[data-testid="servers-search-input"]').setValue('')
    await flushPromises()

    // Expand / Collapse all toggles details disclosures cleanly
    const toggleAllBtn = wrapper.find('[data-testid="servers-toggle-all-btn"]')
    expect(toggleAllBtn.attributes('aria-expanded')).toBe('false')
    await toggleAllBtn.trigger('click')
    await flushPromises()
    expect(toggleAllBtn.attributes('aria-expanded')).toBe('true')
    expect((wrapper.find('[data-testid="server-details-srv-amber"]').element as HTMLDetailsElement).open).toBe(true)
  })

  it('pages a large fleet, filters by engine, sorts attention-first, and reveals a newly added server', async () => {
    const fleet = Array.from({ length: 60 }, (_, i) =>
      makeServer({
        id: `srv-${i}`,
        name: `Node ${String(i).padStart(2, '0')}`,
        engine: i % 2 === 0 ? 'mssql' : 'postgres',
        last_audit_status: i === 59 ? 'amber' : 'green',
        last_audit_json: '',
      })
    )
    const saveServer = vi
      .fn()
      .mockImplementation(async (req) => makeServer({ ...req, id: 'srv-new', last_audit_status: '', last_audit_json: '' }))
    setApiOverride(createMockApi({ listServers: vi.fn().mockResolvedValue(fleet), saveServer }))

    const wrapper = mount(ServersView)
    await flushPromises()
    const cards = () => wrapper.findAll('[data-testid^="server-card-"]')
    const summary = () => wrapper.find('[data-testid="servers-count-summary"]').text()

    // Only the first page is rendered; "show more" adds another page
    expect(cards()).toHaveLength(25)
    expect(summary()).toBe('Mostrando 25 de 60 servidores')
    await wrapper.find('[data-testid="servers-show-more-btn"]').trigger('click')
    expect(cards()).toHaveLength(50)

    // Engine filter narrows the list and resets paging
    await wrapper.find('[data-testid="servers-engine-filter"]').setValue('postgres')
    expect(cards()).toHaveLength(25)
    expect(summary()).toBe('Mostrando 25 de 30 coincidencias (60 servidores en total)')

    // Attention-first puts the only amber server on top
    await wrapper.find('[data-testid="servers-sort-select"]').setValue('attention')
    expect(cards()[0]?.attributes('data-testid')).toBe('server-card-srv-59')

    // A new server that would land outside the page/filters is searched for so it is on screen
    await wrapper.find('[data-testid="add-server-btn"]').trigger('click')
    await wrapper.find('[data-testid="server-name-input"]').setValue('Zeta DB')
    await wrapper.find('[data-testid="server-host-input"]').setValue('10.9.9.9')
    await wrapper.find('[data-testid="server-form-modal"] form').trigger('submit.prevent')
    await flushPromises()
    expect((wrapper.find('[data-testid="servers-search-input"]').element as HTMLInputElement).value).toBe('Zeta DB')
    expect(cards().map((c) => c.attributes('data-testid'))).toEqual(['server-card-srv-new'])
  })

  it('renders per-server error callout cleanly and expands tejonmap_ro script on 1-click button', async () => {
    const srv1 = makeServer({ id: 'srv-1', name: 'SQL-Amber', last_audit_status: 'amber', ro_override_allowed: false })
    const srv2 = makeServer({ id: 'srv-2', name: 'PG-Broken', engine: 'postgres', last_audit_status: 'green', last_audit_json: JSON.stringify({ status: 'green', issues: [], warnings: [], recommended_ro_script: '' }) })
    const startScan = vi.fn().mockRejectedValue(new Error('timeout conectando a PG-Broken'))

    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([srv1, srv2]),
        startScan,
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    await wrapper.find('[data-testid="scan-btn-srv-2"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="server-error-srv-2"]').text()).toContain('timeout conectando a PG-Broken')
    expect(wrapper.find('[data-testid="server-error-srv-1"]').exists()).toBe(false)

    // Clicking "Ver script tejonmap_ro" opens srv-1 details & SQL script block
    await wrapper.find('[data-testid="open-script-btn-srv-1"]').trigger('click')
    await flushPromises()
    expect((wrapper.find('[data-testid="server-details-srv-1"]').element as HTMLDetailsElement).open).toBe(true)
    expect((wrapper.find('[data-testid="audit-script-details-srv-1"]').element as HTMLDetailsElement).open).toBe(true)
  })

  it('keeps <=2 scan warnings open and collapses >2 scan warnings into a compact scrollable panel', async () => {
    const srv = makeServer({
      id: 'srv-w',
      last_audit_status: 'green',
      last_audit_json: JSON.stringify({ status: 'green', issues: [], warnings: [], recommended_ro_script: '' }),
    })
    let onWarning: ((evt: ScanWarningEvent) => void) | undefined

    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([srv]),
        eventsOn: vi.fn().mockImplementation((eventName, cb) => {
          if (eventName === 'scan:warning') {
            onWarning = cb as (evt: ScanWarningEvent) => void
          }
          return () => {}
        }),
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    onWarning?.({ scan_run_id: 'run-w', server_id: 'srv-w', database: 'msdb', warning: 'warning 1' })
    onWarning?.({ scan_run_id: 'run-w', server_id: 'srv-w', database: 'msdb', warning: 'warning 2' })
    await flushPromises()

    const detailsEl = wrapper.find('[data-testid="scan-warnings-details-srv-w"]').element as HTMLDetailsElement
    expect(detailsEl.open).toBe(true)

    onWarning?.({ scan_run_id: 'run-w', server_id: 'srv-w', database: 'msdb', warning: 'warning 3' })
    await flushPromises()

    expect(detailsEl.open).toBe(false)
    expect(wrapper.find('[data-testid="scan-warnings-details-srv-w"] ul').classes()).toContain('max-h-40')
  })

  it('requires password re-entry on target host change, defaults new server to secure TLS, and confirms force_overwrite in BundleModal', async () => {
    const srv = makeServer({ id: 'srv-edit', tls_mode: '' as TLSMode, trust_server_cert: false, scanning: true })
    const testConnectionDraft = vi.fn().mockResolvedValue({ status: 'green', issues: [], warnings: [], recommended_ro_script: '' })
    const saveServer = vi.fn().mockResolvedValue(srv)
    setApiOverride(createMockApi({ listServers: vi.fn().mockResolvedValue([srv]), testConnectionDraft, saveServer }))

    const wrapper = mount(ServersView)
    await flushPromises()

    // While scanning, edit & delete buttons on ServerCard must be disabled.
    const deleteBtn = wrapper.find('[data-testid="delete-btn-srv-edit"]').element as HTMLButtonElement
    expect(deleteBtn.disabled).toBe(true)

    // Create modal defaults to tls_mode 'true' and trust_server_cert false.
    await wrapper.find('[data-testid="add-server-btn"]').trigger('click')
    await flushPromises()
    expect((wrapper.find('[data-testid="server-tls-select"]').element as HTMLSelectElement).value).toBe('true')
    expect((wrapper.find('[data-testid="server-trust-cert-checkbox"]').element as HTMLInputElement).checked).toBe(false)
    await wrapper.find('[data-testid="server-form-modal"] button').trigger('click')
    await flushPromises()

    // Edit non-scanning server and alter host -> password re-entry warning blocks test & save until typed.
    const idleSrv = makeServer({ id: 'srv-idle', host: 'old.host.local', has_saved_password: true, scanning: false })
    setApiOverride(createMockApi({ listServers: vi.fn().mockResolvedValue([idleSrv]), testConnectionDraft, saveServer }))
    const editWrapper = mount(ServersView)
    await flushPromises()
    await editWrapper.find('[data-testid="server-card-srv-idle"] button[aria-label*="Prod SQL 01"]').trigger('click')
    await flushPromises()

    await editWrapper.find('[data-testid="server-host-input"]').setValue('new.host.local')
    await flushPromises()
    expect(editWrapper.find('[data-testid="password-reentry-warning"]').exists()).toBe(true)
    expect((editWrapper.find('[data-testid="test-connection-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((editWrapper.find('[data-testid="server-save-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    await editWrapper.find('[data-testid="server-password-input"]').setValue('ReenteredPass1!')
    await flushPromises()
    expect((editWrapper.find('[data-testid="server-save-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    // BundleModal force_overwrite requires confirmation dialog before calling importTeamBundle.
    const importTeamBundle = vi.fn().mockResolvedValue({
      switched_workspace: false,
      preview: {
        status: 'ready_to_merge',
        exported_by: 'alice',
        exported_at: '2026-12-01',
        content_sha256: 'abc123def456',
        conflicts: [],
        diff_summary: { servers_added: 1, servers_updated: 0, objects_added: 1, objects_updated: 0, routines_added: 0, routines_updated: 0, annotations_added: 0, annotations_updated: 0, manual_links_added: 0, presets_added: 0 },
      },
    })
    setApiOverride(
      createMockApi({
        selectBundleFile: vi.fn().mockResolvedValue('team.tejonmap'),
        previewTeamBundle: vi.fn().mockResolvedValue({
          status: 'ready_to_merge',
          exported_by: 'alice',
          exported_at: '2026-12-01',
          content_sha256: 'abc123def456',
          conflicts: [],
          diff_summary: { servers_added: 1, servers_updated: 0, objects_added: 1, objects_updated: 0, routines_added: 0, routines_updated: 0, annotations_added: 0, annotations_updated: 0, manual_links_added: 0, presets_added: 0 },
        }),
        importTeamBundle,
      })
    )
    const bundleWrapper = mount(BundleModal, { props: { open: true } })
    await bundleWrapper.find('[data-testid="bundle-tab-import"]').trigger('click')
    await bundleWrapper.find('[data-testid="select-bundle-file-btn"]').trigger('click')
    await flushPromises()
    await bundleWrapper.find('[data-testid="bundle-import-passphrase"]').setValue('import-secret-pass')
    await bundleWrapper.find('[data-testid="bundle-preview-btn"]').trigger('click')
    await flushPromises()
    await bundleWrapper.find('[data-testid="bundle-policy-select"]').setValue('force_overwrite')
    await bundleWrapper.find('[data-testid="bundle-apply-btn"]').trigger('click')
    await flushPromises()

    expect(importTeamBundle).not.toHaveBeenCalled()
    expect(bundleWrapper.find('[data-testid="bundle-force-confirm-modal"]').exists()).toBe(true)
    await bundleWrapper.find('[data-testid="bundle-force-confirm-btn"]').trigger('click')
    await flushPromises()
    expect(importTeamBundle).toHaveBeenCalledWith(
      expect.objectContaining({
        passphrase: 'import-secret-pass',
        expected_sha256: 'abc123def456',
        import_mode: 'merge',
        policy: 'force_overwrite',
      })
    )

    // Changing passphrase invalidates previous preview
    await bundleWrapper.find('[data-testid="bundle-import-passphrase"]').setValue('changed-pass')
    await flushPromises()
    expect((bundleWrapper.find('[data-testid="bundle-apply-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect(bundleWrapper.text()).not.toContain('abc123def456')
  })

  it('ignores host case-only edits, demands password re-entry on TLS/trust changes, and skips when save_password is off', async () => {
    const idleSrv = makeServer({
      id: 'srv-tls',
      host: 'db.local',
      tls_mode: 'true',
      trust_server_cert: false,
      has_saved_password: true,
      save_password: true,
      scanning: false,
    })
    setApiOverride(createMockApi({ listServers: vi.fn().mockResolvedValue([idleSrv]) }))
    const wrapper = mount(ServersView)
    await flushPromises()

    await wrapper.find('[data-testid="server-card-srv-tls"] button[aria-label*="Prod SQL 01"]').trigger('click')
    await flushPromises()

    // Case-only host change must NOT require password re-entry
    await wrapper.find('[data-testid="server-host-input"]').setValue('DB.LOCAL')
    await flushPromises()
    expect(wrapper.find('[data-testid="password-reentry-warning"]').exists()).toBe(false)

    // Changing tls_mode requires password re-entry while save_password is checked
    await wrapper.find('[data-testid="server-tls-select"]').setValue('disable')
    await flushPromises()
    expect(wrapper.find('[data-testid="password-reentry-warning"]').exists()).toBe(true)

    // Unchecking save_password clears the saved-password re-entry gate
    await wrapper.find('#server-form-save-password').setValue(false)
    await flushPromises()
    expect(wrapper.find('[data-testid="password-reentry-warning"]').exists()).toBe(false)
  })

  it('B5/B4: amber dialog displays audited_at (never last_scanned_at), disables confirm on empty issues/non-amber, allows revoking override without report, and notifies when delete clears basket', async () => {
    const amberSrv = makeServer({
      id: 'srv-amber-audit',
      name: 'Amber Audited',
      last_audit_status: 'amber',
      ro_override_allowed: false,
      last_scanned_at: '1999-01-01T00:00:00Z',
      last_audit_json: JSON.stringify({
        status: 'amber',
        audited_at: '2026-12-03T12:00:00Z',
        engine_version: '16.0',
        engine_major_version: 16,
        engine_edition: 'Standard',
        issues: [{ code: 'SYSADMIN', severity: 'amber', message: 'Cuenta sysadmin', detail: '' }],
        warnings: [],
        recommended_ro_script: '',
      }),
    })
    const emptyIssuesSrv = makeServer({
      id: 'srv-amber-empty',
      name: 'Amber Empty',
      last_audit_status: 'amber',
      ro_override_allowed: false,
      last_audit_json: JSON.stringify({
        status: 'amber',
        engine_version: '16.0',
        engine_major_version: 16,
        engine_edition: 'Standard',
        issues: [],
        warnings: [],
        recommended_ro_script: '',
      }),
    })
    const overrideNoReportSrv = makeServer({
      id: 'srv-amber-noreport',
      name: 'Amber Override No Report',
      last_audit_status: 'amber',
      ro_override_allowed: true,
      last_audit_json: '',
    })

    const revokeAmberOverride = vi.fn().mockResolvedValue({ ...overrideNoReportSrv, ro_override_allowed: false })
    const deleteServer = vi.fn().mockResolvedValue(undefined)
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([amberSrv, emptyIssuesSrv, overrideNoReportSrv]),
        revokeAmberOverride,
        deleteServer,
      })
    )

    const basket = useContextBasketStore()
    basket.addObjects(['obj-unrelated'], { 'obj-unrelated': 'dbo.Other' })

    const wrapper = mount(ServersView)
    await flushPromises()

    // 1. Audited amber dialog displays audited_at and NEVER last_scanned_at
    await wrapper.find('[data-testid="request-amber-override-srv-amber-audit"]').trigger('click')
    await flushPromises()
    const modal = wrapper.find('[data-testid="amber-override-confirm-modal"]')
    expect(modal.text()).toContain('2026-12-03T12:00:00Z')
    expect(modal.text()).not.toContain('1999-01-01T00:00:00Z')
    await modal.find('[data-testid="amber-confirm-name-input"]').setValue('Amber Audited')
    await modal.find('[data-testid="amber-responsibility-checkbox"]').setValue(true)
    await modal.find('[data-testid="amber-reason-input"]').setValue('Motivo válido para auditoría')
    await flushPromises()
    expect((wrapper.find('[data-testid="confirm-amber-override-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    await wrapper.find('[data-testid="cancel-amber-override-btn"]').trigger('click')
    await flushPromises()

    // 2. Empty issues list disables Confirm button even with inputs filled
    await wrapper.find('[data-testid="request-amber-override-srv-amber-empty"]').trigger('click')
    await flushPromises()
    const emptyModal = wrapper.find('[data-testid="amber-override-confirm-modal"]')
    await emptyModal.find('[data-testid="amber-confirm-name-input"]').setValue('Amber Empty')
    await emptyModal.find('[data-testid="amber-responsibility-checkbox"]').setValue(true)
    await emptyModal.find('[data-testid="amber-reason-input"]').setValue('Motivo válido aunque no hay issues')
    await flushPromises()
    expect((wrapper.find('[data-testid="confirm-amber-override-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect(emptyModal.text()).toContain('fecha desconocida')
    await wrapper.find('[data-testid="cancel-amber-override-btn"]').trigger('click')
    await flushPromises()

    // 3. Server with ro_override_allowed=true and no report allows clicking Revoke override
    const revokeBtn = wrapper.find('[data-testid="revoke-amber-override-srv-amber-noreport"]')
    expect(revokeBtn.exists()).toBe(true)
    await revokeBtn.trigger('click')
    await flushPromises()
    expect(revokeAmberOverride).toHaveBeenCalledWith('srv-amber-noreport')

    // 4. Deleting server with basket items clears basket and shows notice
    await wrapper.find('[data-testid="server-card-srv-amber-audit"] button[aria-label*="Eliminar servidor"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="confirm-delete-server-btn"]').trigger('click')
    await flushPromises()
    expect(basket.totalCount).toBe(0)
    expect(wrapper.find('[data-testid="servers-global-notice"]').exists()).toBe(true)
  })

  it('displays server importance marker badge and quick-jumps to Map, Explorer, and server-filtered Queries', async () => {
    const { useAppStore } = await import('../stores/app')
    const srv = makeServer({ id: 'srv-q', name: 'SQL-CORE', database_count: 3, last_scanned_at: '2026-12-02T00:00:00Z' })
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([srv]),
        listCatalogBookmarks: vi.fn().mockResolvedValue([
          {
            id: 'bm-srv',
            target_kind: 'server',
            target_id: 'srv-q',
            server_id: 'srv-q',
            database_id: '',
            label: 'SQL-CORE',
            group_name: '',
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
    const wrapper = mount(ServersView)
    await flushPromises()

    expect(wrapper.find('[data-testid="server-marker-srv-q"]').text()).toBe('Crítico')

    await wrapper.find('[data-testid="server-open-map-srv-q"]').trigger('click')
    expect(appStore.activeTab).toBe('map')

    await wrapper.find('[data-testid="server-open-explorer-srv-q"]').trigger('click')
    expect(appStore.activeTab).toBe('explorer')

    await wrapper.find('[data-testid="server-open-queries-srv-q"]').trigger('click')
    expect(appStore.activeTab).toBe('queries')
    expect(appStore.consumePendingQueriesServerId()).toBe('srv-q')
  })

  it('enforces enterprise_policy block_amber_override and require_ticket_for_amber, and opens SecurityAuditLogModal from ServersView', async () => {
    const { useAppStore } = await import('../stores/app')
    const amberServer = makeServer({
      id: 'srv-pol',
      name: 'SQL-Policy',
      last_audit_status: 'amber',
      ro_override_allowed: false,
    })
    const listSecurityAuditLog = vi.fn().mockResolvedValue({ entries: [], total: 0 })
    const verifySecurityAuditLog = vi.fn().mockResolvedValue({
      valid: true,
      total_entries: 0,
      first_broken_seq: 0,
      detail: 'verified 0 entries',
    })
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([amberServer]),
        listSecurityAuditLog,
        verifySecurityAuditLog,
      })
    )

    const appStore = useAppStore()
    appStore.status = {
      ...appStore.status,
      enterprise_policy: {
        active: true,
        source: 'registry',
        organization_name: 'Acme Corp',
        block_amber_override: true,
        disable_adhoc_queries: false,
        require_ticket_for_amber: true,
        require_tls_strict: false,
        disable_remote_ai: false,
        enforce_host_redaction: false,
      },
    }

    const wrapper = mount(ServersView)
    await flushPromises()

    // 1. block_amber_override disables request control and displays IT policy notice
    const blockedBanner = wrapper.find('[data-testid="amber-policy-blocked-srv-pol"]')
    expect(blockedBanner.exists()).toBe(true)
    expect(blockedBanner.text()).toContain('política TI')
    const reqBtn = wrapper.find('[data-testid="request-amber-override-srv-pol"]')
    expect((reqBtn.element as HTMLButtonElement).disabled).toBe(true)

    // 2. When block_amber_override is false and require_ticket_for_amber is true, ticket_id is mandatory
    appStore.status = {
      ...appStore.status,
      enterprise_policy: {
        ...appStore.status.enterprise_policy!,
        block_amber_override: false,
        require_ticket_for_amber: true,
      },
    }
    await flushPromises()

    expect((reqBtn.element as HTMLButtonElement).disabled).toBe(false)
    await reqBtn.trigger('click')
    await flushPromises()

    const modal = wrapper.find('[data-testid="amber-override-confirm-modal"]')
    await modal.find('[data-testid="amber-confirm-name-input"]').setValue('SQL-Policy')
    await modal.find('[data-testid="amber-responsibility-checkbox"]').setValue(true)
    await modal.find('[data-testid="amber-reason-input"]').setValue('Revisión urgente autorizada por DBA')
    await flushPromises()

    const confirmBtn = wrapper.find('[data-testid="confirm-amber-override-btn"]')
    expect((confirmBtn.element as HTMLButtonElement).disabled).toBe(true)

    await modal.find('[data-testid="amber-ticket-input"]').setValue('INC-7788')
    await flushPromises()
    expect((confirmBtn.element as HTMLButtonElement).disabled).toBe(false)
    await wrapper.find('[data-testid="cancel-amber-override-btn"]').trigger('click')
    await flushPromises()

    // 3. Security audit button opens SecurityAuditLogModal
    await wrapper.find('[data-testid="open-security-audit-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="security-audit-modal"]').exists()).toBe(true)
    expect(listSecurityAuditLog).toHaveBeenCalled()
    expect(verifySecurityAuditLog).toHaveBeenCalled()
  })

  it('enforces enterprise_policy require_tls_strict in ServerFormModal and ServerCard', async () => {
    const { useAppStore } = await import('../stores/app')
    const insecureServer = makeServer({
      id: 'srv-legacy',
      name: 'SQL-Legacy',
      tls_mode: 'legacy_tls10',
      trust_server_cert: true,
      has_saved_password: false,
      save_password: false,
      last_audit_status: 'green',
      last_audit_json: JSON.stringify({ status: 'green', issues: [], warnings: [], recommended_ro_script: '' }),
    })
    const saveServer = vi.fn().mockImplementation(async (req) => makeServer({ ...insecureServer, ...req }))
    const testConnectionDraft = vi.fn()
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([insecureServer]),
        saveServer,
        testConnectionDraft,
      })
    )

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
        require_tls_strict: true,
        disable_remote_ai: false,
        enforce_host_redaction: false,
      },
    }

    const wrapper = mount(ServersView)
    await flushPromises()

    // ServerCard warns when existing server violates strict TLS
    const cardPolicyWarn = wrapper.find('[data-testid="tls-policy-blocked-srv-legacy"]')
    expect(cardPolicyWarn.exists()).toBe(true)
    expect(cardPolicyWarn.text()).toContain('TLS')

    // Opening Create modal shows IT policy banner, disables disable/legacy_tls10, allows true/strict, forces trust_server_cert=false disabled
    await wrapper.find('[data-testid="add-server-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="server-form-tls-policy-banner"]').exists()).toBe(true)
    const tlsSelect = wrapper.find('[data-testid="server-tls-select"]')
    const optionMap = Object.fromEntries(
      tlsSelect.findAll('option').map((opt) => [opt.attributes('value'), (opt.element as HTMLOptionElement).disabled])
    )
    expect(optionMap.disable).toBe(true)
    expect(optionMap.legacy_tls10).toBe(true)
    expect(optionMap.true).toBe(false)
    expect(optionMap.strict).toBe(false)

    const trustCheckbox = wrapper.find('[data-testid="server-trust-cert-checkbox"]').element as HTMLInputElement
    expect(trustCheckbox.checked).toBe(false)
    expect(trustCheckbox.disabled).toBe(true)

    // Close create modal
    await wrapper.find('[data-testid="server-form-modal"] button').trigger('click')
    await flushPromises()

    // Edit existing non-compliant server: trust_server_cert forced false & disabled, save blocked until TLS switched to true/strict
    await wrapper.find('[data-testid="server-card-srv-legacy"] button[aria-label*="SQL-Legacy"]').trigger('click')
    await flushPromises()

    const editTrustCheckbox = wrapper.find('[data-testid="server-trust-cert-checkbox"]').element as HTMLInputElement
    expect(editTrustCheckbox.checked).toBe(false)
    expect(editTrustCheckbox.disabled).toBe(true)
    expect(wrapper.find('[data-testid="server-form-tls-violation"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="server-save-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect((wrapper.find('[data-testid="test-connection-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    await wrapper.find('[data-testid="server-form-modal"] form').trigger('submit.prevent')
    await flushPromises()
    expect(saveServer).not.toHaveBeenCalled()
    expect(testConnectionDraft).not.toHaveBeenCalled()

    // Switching TLS mode to strict clears violation and permits saving with trust_server_cert = false
    await wrapper.find('[data-testid="server-tls-select"]').setValue('strict')
    await flushPromises()
    expect(wrapper.find('[data-testid="server-form-tls-violation"]').exists()).toBe(false)
    expect((wrapper.find('[data-testid="server-save-btn"]').element as HTMLButtonElement).disabled).toBe(false)

    await wrapper.find('[data-testid="server-form-modal"] form').trigger('submit.prevent')
    await flushPromises()
    expect(saveServer).toHaveBeenCalledWith(
      expect.objectContaining({
        id: 'srv-legacy',
        tls_mode: 'strict',
        trust_server_cert: false,
      })
    )
  })

  it('explains disabled AMBER modal requirements, caps >25 issues, flags missing report on card, and keeps ephemeral password across audit', async () => {
    const manyIssues = Array.from({ length: 30 }, (_, i) => ({
      code: 'EXCESSIVE_DB_ROLE',
      severity: 'amber',
      message: `db_owner on DB_${i + 1}`,
      detail: 'Revoke db_owner',
    }))
    const amberManySrv = makeServer({
      id: 'srv-many',
      name: 'Prod SQL 01',
      save_password: false,
      has_saved_password: false,
      last_audit_status: 'amber',
      last_audit_json: JSON.stringify({
        status: 'amber',
        audited_at: '2026-12-22T10:00:00Z',
        engine_version: '16.0',
        engine_edition: 'Enterprise',
        issues: manyIssues,
        warnings: [],
        recommended_ro_script: '',
      }),
    })
    const amberEmptyIssuesSrv = makeServer({
      id: 'srv-noissues',
      name: 'No Issues Amber',
      last_audit_status: 'amber',
      last_audit_json: JSON.stringify({
        status: 'amber',
        audited_at: '2026-12-22T10:00:00Z',
        engine_version: '16.0',
        engine_edition: 'Enterprise',
        issues: [{ code: 'MISSING_VIEW_DEFINITION', severity: 'red', message: 'missing', detail: '' }],
        warnings: [],
        recommended_ro_script: '',
      }),
    })
    const amberNoReportSrv = makeServer({
      id: 'srv-noreport',
      name: 'No Report Amber',
      last_audit_status: 'amber',
      last_audit_json: '',
    })

    const testAndAuditServer = vi.fn().mockResolvedValue(JSON.parse(amberManySrv.last_audit_json))
    const startScan = vi.fn().mockResolvedValue('run-1')
    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([amberManySrv, amberEmptyIssuesSrv, amberNoReportSrv]),
        testAndAuditServer,
        startScan,
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    // 1. ServerCard with amber status and no audit report renders explicit re-audit notice
    expect(wrapper.find('[data-testid="amber-requires-audit-notice-srv-noreport"]').exists()).toBe(true)

    // 2. handleAudit preserves ephemeral password for the subsequent scan
    const ephemInput = wrapper.find('#ephemeral-srv-many')
    await ephemInput.setValue('TempSecret!99')
    await wrapper.find('[data-testid="audit-btn-srv-many"]').trigger('click')
    await flushPromises()
    expect((wrapper.find('#ephemeral-srv-many').element as HTMLInputElement).value).toBe('TempSecret!99')

    // 3. Modal caps >25 issues with show-all toggle and explains pending/mismatched fields
    await wrapper.find('[data-testid="request-amber-override-srv-many"]').trigger('click')
    await flushPromises()
    const modal = wrapper.find('[data-testid="amber-override-confirm-modal"]')
    expect(modal.findAll('ul li')).toHaveLength(25)
    const showAllBtn = modal.find('[data-testid="amber-issues-show-all"]')
    expect(showAllBtn.exists()).toBe(true)
    await showAllBtn.trigger('click')
    await flushPromises()
    expect(modal.findAll('ul li')).toHaveLength(30)

    await modal.find('[data-testid="amber-confirm-name-input"]').setValue('prod sql 01')
    await modal.find('[data-testid="amber-reason-input"]').setValue('abc')
    await flushPromises()
    const missingBox = modal.find('[data-testid="amber-missing-requirements"]')
    expect(missingBox.exists()).toBe(true)
    expect(modal.text()).toMatch(/mayúsculas|case/i)
    expect(missingBox.text()).toMatch(/responsabilidad|responsibility/i)
    expect((modal.find('[data-testid="confirm-amber-override-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    await modal.find('[data-testid="cancel-amber-override-btn"]').trigger('click')
    await flushPromises()

    // 4. Modal shows explicit alert when report lacks verifiable AMBER-severity issues
    await wrapper.find('[data-testid="request-amber-override-srv-noissues"]').trigger('click')
    await flushPromises()
    const noIssuesModal = wrapper.find('[data-testid="amber-override-confirm-modal"]')
    expect(noIssuesModal.find('[data-testid="amber-missing-findings-alert"]').exists()).toBe(true)
    await noIssuesModal.find('[data-testid="cancel-amber-override-btn"]').trigger('click')
  })

  it('shows visible Select DBs button and 1-click retry/adjust bar for persisted and live failed DBs', async () => {
    const failedList = ['GAO_DAVTEGANTT', 'GCOV_Programacion']
    const srv = makeServer({
      id: 'srv-failed',
      name: 'SQL-147',
      last_audit_status: 'green',
      last_audit_json: JSON.stringify({ status: 'green', issues: [], warnings: [], recommended_ro_script: '' }),
      last_scan_failed_dbs: failedList,
    })
    const startScanWithOptions = vi.fn().mockResolvedValue('run-retry')
    const listServerDatabases = vi.fn().mockResolvedValue([
      { id: 'db-1', server_id: 'srv-failed', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 10, metadata_json: '', last_seen_at: '' },
      { id: 'db-2', server_id: 'srv-failed', name: 'GCOV_Programacion', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 5, metadata_json: '', last_seen_at: '' },
    ])
    let onDone: ((evt: ScanDoneEvent) => void) | undefined

    setApiOverride(
      createMockApi({
        listServers: vi.fn().mockResolvedValue([srv]),
        listServerDatabases,
        startScanWithOptions,
        eventsOn: vi.fn().mockImplementation((eventName, cb) => {
          if (eventName === 'scan:done') onDone = cb as (evt: ScanDoneEvent) => void
          return () => {}
        }),
      })
    )

    const wrapper = mount(ServersView)
    await flushPromises()

    // Visible label on scan options button
    expect(wrapper.find('[data-testid="scan-options-btn-srv-failed"]').text().trim().length).toBeGreaterThan(0)

    // Persisted failed DB bar visible on initial render
    const bar = wrapper.find('[data-testid="scan-failed-dbs-bar-srv-failed"]')
    expect(bar.exists()).toBe(true)
    expect(bar.text()).toContain('GAO_DAVTEGANTT')
    expect(bar.text()).toContain('GCOV_Programacion')

    // 1-click retry calls startScanWithOptions with force_full_scan: true
    await wrapper.find('[data-testid="retry-failed-dbs-btn-srv-failed"]').trigger('click')
    await flushPromises()
    expect(startScanWithOptions).toHaveBeenCalledWith({
      server_id: 'srv-failed',
      ephemeral_password: '',
      load_profile: 'ultra_low',
      include_system_dbs: false,
      target_databases: failedList,
      force_full_scan: true,
    })

    // Live scan:done updates the bar to only remaining failed DB
    onDone?.({
      scan_run_id: 'run-retry',
      server_id: 'srv-failed',
      status: 'partial',
      db_count: 1,
      object_count: 10,
      routine_count: 2,
      failed_databases: ['GAO_DAVTEGANTT'],
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="scan-failed-dbs-bar-srv-failed"]').text()).toContain('GAO_DAVTEGANTT')
    expect(wrapper.find('[data-testid="scan-failed-dbs-bar-srv-failed"]').text()).not.toContain('GCOV_Programacion')

    // Adjust selection opens ScanOptionsModal preselected with the remaining failed DB
    await wrapper.find('[data-testid="select-failed-dbs-btn-srv-failed"]').trigger('click')
    await flushPromises()
    const modal = wrapper.find('[data-testid="scan-options-modal"]')
    expect(modal.exists()).toBe(true)
    expect((modal.find('[data-testid="scan-scope-selected"]').element as HTMLInputElement).checked).toBe(true)
    expect((modal.find('[data-testid="scan-opts-incremental"]').element as HTMLInputElement).checked).toBe(false)
    expect(modal.text()).toContain('GAO_DAVTEGANTT')

    // Clean scan:done clears the bar
    onDone?.({
      scan_run_id: 'run-clean',
      server_id: 'srv-failed',
      status: 'completed',
      db_count: 1,
      object_count: 10,
      routine_count: 2,
      failed_databases: [],
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="scan-failed-dbs-bar-srv-failed"]').exists()).toBe(false)
  })
})
