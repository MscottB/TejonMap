import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AccessGovernanceView from './AccessGovernanceView.vue'
import { resetApiOverride, setApiOverride, type AccessGovernanceReport, type PrincipalAccessDetail, type TejonApi } from '../types/api'

function makeSampleReport(): AccessGovernanceReport {
  return {
    server_id: 'srv-1',
    server_name: 'SQL-ERP-PROD',
    engine: 'mssql',
    visibility: {
      level: 'partial',
      can_scan_principals: true,
      can_scan_permissions: true,
      can_scan_sessions: false,
      last_scanned_at: '2026-12-09T10:00:00Z',
      limitations: [
        {
          code: 'MISSING_VIEW_SERVER_STATE',
          severity: 'amber',
          scope: 'sessions',
          message: 'Missing VIEW SERVER STATE server permission',
          remediation_sql: 'GRANT VIEW SERVER STATE TO [tejonmap_ro];',
        },
      ],
      warnings: ['active sessions skipped: permission denied'],
    },
    summary: {
      total_accounts: 2,
      system_principals: 1,
      admin_accounts: 0,
      write_accounts: 1,
      execute_accounts: 0,
      read_only_accounts: 1,
      disabled_accounts: 0,
      documented_accounts: 0,
      undocumented_accounts: 2,
    },
    databases: [
      { id: 'db-1', server_id: 'srv-1', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 100, metadata_json: '', last_seen_at: '' },
      { id: 'db-2', server_id: 'srv-1', name: 'Reporting', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 50, metadata_json: '', last_seen_at: '' },
    ],
    accounts: [
      {
        principal: { id: 'p-ventas', server_id: 'srv-1', database_id: '', name: 'app_ventas', principal_type: 'SQL_LOGIN', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: '',
        is_system: false,
        access_level: 'write',
        inherited_roles: ['rol_ventas_exec'],
        databases: ['CoreERP'],
        routine_count: 2,
        object_count: 1,
        permission_count: 3,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/_server/app_ventas',
        custody: null,
      },
      {
        principal: { id: 'p-bi', server_id: 'srv-1', database_id: '', name: 'svc_bi_ro', principal_type: 'SQL_LOGIN', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: '',
        is_system: false,
        access_level: 'read',
        inherited_roles: [],
        databases: ['Reporting'],
        routine_count: 0,
        object_count: 1,
        permission_count: 1,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/_server/svc_bi_ro',
        custody: null,
      },
      {
        principal: { id: 'p-sa', server_id: 'srv-1', database_id: '', name: 'sa', principal_type: 'SQL_LOGIN', is_superuser_or_sysadmin: true, is_disabled: false, metadata_json: '' },
        database_name: '',
        is_system: true,
        access_level: 'admin',
        inherited_roles: [],
        databases: [],
        routine_count: 0,
        object_count: 0,
        permission_count: 0,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/_server/sa',
        custody: null,
      },
    ],
  }
}

function makeDetail(report: AccessGovernanceReport): PrincipalAccessDetail {
  return {
    account: report.accounts[0]!,
    inherited_roles: [
      { id: 'dp-role', server_id: 'srv-1', database_id: 'db-1', name: 'rol_ventas_exec', principal_type: 'DATABASE_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
    ],
    member_principals: [],
    database_access: [
      { database_id: 'db-1', database_name: 'CoreERP', access_level: 'write', roles: ['rol_ventas_exec'], permission_count: 3, routine_count: 2, write_permission_count: 1, deny_count: 0 },
    ],
    routines: [
      { database_id: 'db-1', database_name: 'CoreERP', routine_id: 'rt-1', schema_name: 'dbo', routine_name: 'sp_CreateOrder', routine_type: 'PROCEDURE', permission_name: 'EXECUTE', state: 'GRANT', via_role: 'rol_ventas_exec', association_kind: 'role_permission' },
      { database_id: 'db-1', database_name: 'CoreERP', routine_id: 'rt-2', schema_name: 'dbo', routine_name: 'sp_AuditSale', routine_type: 'PROCEDURE', permission_name: 'EXECUTE AS', state: 'GRANT', association_kind: 'execute_as' },
    ],
    objects: [
      { database_id: 'db-1', database_name: 'CoreERP', scope_type: 'OBJECT_OR_COLUMN', object_name: 'dbo.Orders', object_type: 'TABLE', permission_name: 'INSERT', state: 'GRANT', is_write: true },
    ],
    sessions: [],
  }
}

async function mountWith(report: AccessGovernanceReport): Promise<VueWrapper> {
  const mockApi: Partial<TejonApi> = {
    listServers: vi.fn().mockResolvedValue([
      { id: 'srv-1', name: 'SQL-ERP-PROD', engine: 'mssql', last_scanned_at: '2026-12-09T10:00:00Z' },
    ]),
    getServerAccessGovernance: vi.fn().mockResolvedValue(report),
    getPrincipalAccessDetail: vi.fn().mockResolvedValue(makeDetail(report)),
    eventsOn: vi.fn().mockReturnValue(() => {}),
  }
  setApiOverride(mockApi as TejonApi)
  const wrapper = mount(AccessGovernanceView)
  await flushPromises()
  return wrapper
}

function rowIds(wrapper: VueWrapper): string[] {
  return wrapper.findAll('[data-testid^="access-row-"]').map((row) => row.attributes('data-testid') ?? '')
}

describe('AccessGovernanceView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    vi.useRealTimers()
    resetApiOverride()
  })

  it('sorts the account list by name and by permission count', async () => {
    const report = makeSampleReport()
    const [ventas, bi, sa] = report.accounts
    report.accounts = [
      ventas!,
      bi!,
      { ...bi!, principal: { ...bi!.principal, id: 'p-aaa', name: 'aaa_reader' }, permission_count: 2, custody_key: 'srv-1/_server/aaa_reader' },
      sa!,
    ]
    const wrapper = await mountWith(report)

    // Default keeps the server order.
    expect(rowIds(wrapper)).toEqual(['access-row-p-ventas', 'access-row-p-bi', 'access-row-p-aaa'])

    await wrapper.find('[data-testid="access-sort-select"]').setValue('name')
    expect(rowIds(wrapper)).toEqual(['access-row-p-aaa', 'access-row-p-ventas', 'access-row-p-bi'])

    await wrapper.find('[data-testid="access-sort-select"]').setValue('permissions')
    expect(rowIds(wrapper)).toEqual(['access-row-p-ventas', 'access-row-p-aaa', 'access-row-p-bi'])
  })

  it('filters by inherited role after the typing pause', async () => {
    const wrapper = await mountWith(makeSampleReport())
    vi.useFakeTimers()

    await wrapper.find('[data-testid="access-role-filter"]').setValue('rol_ventas_exec')
    // Debounced: nothing changes until the pause elapses.
    expect(rowIds(wrapper)).toEqual(['access-row-p-ventas', 'access-row-p-bi'])

    await vi.advanceTimersByTimeAsync(250)
    expect(rowIds(wrapper)).toEqual(['access-row-p-ventas'])
    expect(wrapper.find('[data-testid="access-count"]').text()).toContain('1')
  })

  it('shows only accounts with active sessions when the toggle is on', async () => {
    const report = makeSampleReport()
    report.accounts[1]!.active_session_count = 2
    const wrapper = await mountWith(report)

    await wrapper.find('[data-testid="access-sessions-only"]').setValue(true)
    expect(rowIds(wrapper)).toEqual(['access-row-p-bi'])

    await wrapper.find('[data-testid="access-sort-select"]').setValue('sessions')
    await wrapper.find('[data-testid="access-sessions-only"]').setValue(false)
    expect(rowIds(wrapper)).toEqual(['access-row-p-bi', 'access-row-p-ventas'])
  })

  it('finds accounts by observed application and custody notes', async () => {
    const report = makeSampleReport()
    report.accounts[1]!.observed_apps = ['PowerBI Gateway']
    report.accounts[0]!.custody = {
      assigned_to: 'Equipo Ventas',
      owner_area: '',
      ticket_ref: '',
      granted_at: '',
      purpose: '',
      notes: 'Rotar clave en marzo',
      updated_at: '',
    }
    const wrapper = await mountWith(report)
    vi.useFakeTimers()

    await wrapper.find('[data-testid="access-search-input"]').setValue('powerbi')
    await vi.advanceTimersByTimeAsync(250)
    expect(rowIds(wrapper)).toEqual(['access-row-p-bi'])

    await wrapper.find('[data-testid="access-search-input"]').setValue('rotar clave')
    await vi.advanceTimersByTimeAsync(250)
    expect(rowIds(wrapper)).toEqual(['access-row-p-ventas'])
  })

  it('clears every active filter with one button', async () => {
    const report = makeSampleReport()
    report.accounts[1]!.active_session_count = 2
    const wrapper = await mountWith(report)
    vi.useFakeTimers()

    expect(wrapper.find('[data-testid="access-clear-filters"]').exists()).toBe(false)

    await wrapper.find('[data-testid="access-sessions-only"]').setValue(true)
    await wrapper.find('[data-testid="access-role-filter"]').setValue('rol_ventas_exec')
    await wrapper.find('[data-testid="access-search-input"]').setValue('app_ventas')
    await wrapper.find('[data-testid="access-type-filter"]').setValue('login')
    await wrapper.find('[data-testid="access-db-select"]').setValue('CoreERP')
    await vi.advanceTimersByTimeAsync(250)
    expect(rowIds(wrapper)).toEqual([])
    expect(wrapper.find('[data-testid="access-count"]').text()).toContain('0')

    await wrapper.find('[data-testid="access-clear-filters"]').trigger('click')
    expect(rowIds(wrapper)).toEqual(['access-row-p-ventas', 'access-row-p-bi'])
    expect((wrapper.find('[data-testid="access-role-filter"]').element as HTMLInputElement).value).toBe('')
    expect((wrapper.find('[data-testid="access-search-input"]').element as HTMLInputElement).value).toBe('')
    expect((wrapper.find('[data-testid="access-sessions-only"]').element as HTMLInputElement).checked).toBe(false)
    expect(wrapper.find('[data-testid="access-clear-filters"]').exists()).toBe(false)
  })

  it('switches to the by-object mode and back', async () => {
    const wrapper = await mountWith(makeSampleReport())

    await wrapper.get('[data-testid="access-mode-objects"]').trigger('click')
    expect(wrapper.find('[data-testid="access-search-input"]').exists()).toBe(false)
    expect(wrapper.findComponent({ name: 'AccessByObjectPanel' }).props('serverId')).toBe('srv-1')

    await wrapper.get('[data-testid="access-mode-accounts"]').trigger('click')
    expect(rowIds(wrapper)).toContain('access-row-p-ventas')
  })

  it('displays visibility limitations with remediation SQL, saves custody, lists associated SPs, and exports CSV', async () => {
    const report = makeSampleReport()
    const detail = makeDetail(report)

    const saveCustodySpy = vi.fn().mockResolvedValue({
      assigned_to: 'Equipo Facturación',
      owner_area: 'Finanzas',
      ticket_ref: 'INC-441',
      granted_at: '2026-05-10',
      purpose: 'API Ventas',
      notes: 'Revisar cada trimestre',
      updated_at: '2026-12-09T12:00:00Z',
    })
    const exportSpy = vi.fn().mockResolvedValue('C:\\Exports\\accesos_SQL-ERP-PROD.csv')

    const mockApi: Partial<TejonApi> = {
      listServers: vi.fn().mockResolvedValue([
        {
          id: 'srv-1',
          name: 'SQL-ERP-PROD',
          engine: 'mssql',
          host: '10.0.0.20',
          port: 1433,
          instance_name: '',
          default_db: 'master',
          auth_mode: 'sql',
          username: 'tejonmap_ro',
          tls_mode: 'disable',
          trust_server_cert: true,
          save_password: false,
          ro_override_allowed: false,
          last_audit_status: 'amber',
          last_scanned_at: '2026-12-09T10:00:00Z',
          has_saved_password: false,
          scanning: false,
        },
      ]),
      getServerAccessGovernance: vi.fn().mockResolvedValue(report),
      getPrincipalAccessDetail: vi.fn().mockResolvedValue(detail),
      savePrincipalCustody: saveCustodySpy,
      saveTextExportFile: exportSpy,
      eventsOn: vi.fn().mockReturnValue(() => {}),
    }
    setApiOverride(mockApi as TejonApi)

    const wrapper = mount(AccessGovernanceView)
    await flushPromises()

    // 1. Visibility limitation banner & remediation SQL rendered.
    const banner = wrapper.find('[data-testid="access-visibility-limited"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('MISSING_VIEW_SERVER_STATE')
    expect(banner.text()).toContain('GRANT VIEW SERVER STATE TO [tejonmap_ro];')

    // 2. Non-system accounts shown by default (sa hidden).
    expect(wrapper.find('[data-testid="access-row-p-ventas"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-row-p-bi"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-row-p-sa"]').exists()).toBe(false)

    // 3. Filter by database Reporting -> shows only svc_bi_ro.
    await wrapper.find('[data-testid="access-db-select"]').setValue('Reporting')
    expect(wrapper.find('[data-testid="access-row-p-ventas"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-row-p-bi"]').exists()).toBe(true)
    await wrapper.find('[data-testid="access-db-select"]').setValue('')

    // 4. Save custody record and verify table row updates immediately.
    expect(wrapper.find('[data-testid="access-summary"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-count"]').text()).toContain('2')
    await wrapper.find('[data-testid="access-type-filter"]').setValue('user')
    expect(wrapper.find('[data-testid="access-row-p-ventas"]').exists()).toBe(false)
    await wrapper.find('[data-testid="access-type-filter"]').setValue('all')
    await wrapper.find('[data-testid="access-tab-custody"]').trigger('click')
    await wrapper.find('[data-testid="custody-assigned-to"]').setValue('Equipo Facturación')
    await wrapper.find('[data-testid="custody-owner-area"]').setValue('Finanzas')
    await wrapper.find('[data-testid="custody-ticket-ref"]').setValue('INC-441')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(saveCustodySpy).toHaveBeenCalledWith(
      expect.objectContaining({
        server_id: 'srv-1',
        principal_name: 'app_ventas',
        assigned_to: 'Equipo Facturación',
        owner_area: 'Finanzas',
        ticket_ref: 'INC-441',
      })
    )
    expect(wrapper.find('[data-testid="access-row-p-ventas"]').text()).toContain('Equipo Facturación')

    // 5. Switch to SPs & Functions tab -> verifies role-inherited + EXECUTE AS routines.
    await wrapper.find('[data-testid="access-tab-routines"]').trigger('click')
    expect(wrapper.text()).toContain('dbo.sp_CreateOrder')
    expect(wrapper.text()).toContain('dbo.sp_AuditSale')
    expect(wrapper.text()).toContain('EXECUTE AS')

    // 6. Export CSV calls native save dialog with custody and account info.
    await wrapper.find('[data-testid="access-export-csv"]').trigger('click')
    await flushPromises()
    expect(exportSpy).toHaveBeenCalledWith(
      'accesos_SQL-ERP-PROD.csv',
      'CSV (*.csv)',
      '*.csv',
      expect.stringContaining('Equipo Facturación')
    )
  })

  it('unifies repeated credentials by default, separates accounts from roles, and shows total vs filtered counts', async () => {
    const report = makeSampleReport()
    report.accounts.push(
      {
        principal: { id: 'dp-ventas-1', server_id: 'srv-1', database_id: 'db-1', name: 'app_ventas', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: 'CoreERP',
        is_system: false,
        is_role: false,
        linked_login_id: 'p-ventas',
        access_level: 'write',
        inherited_roles: [],
        databases: ['CoreERP'],
        routine_count: 1,
        object_count: 1,
        permission_count: 2,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/CoreERP/app_ventas',
        custody: null,
      },
      {
        principal: { id: 'dp-orphan-1', server_id: 'srv-1', database_id: 'db-1', name: 'svc_legacy', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: 'CoreERP',
        is_system: false,
        is_role: false,
        access_level: 'read',
        inherited_roles: [],
        databases: ['CoreERP'],
        routine_count: 0,
        object_count: 1,
        permission_count: 1,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/CoreERP/svc_legacy',
        custody: null,
      },
      {
        principal: { id: 'dp-orphan-2', server_id: 'srv-1', database_id: 'db-2', name: 'svc_legacy', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: 'Reporting',
        is_system: false,
        is_role: false,
        access_level: 'write',
        inherited_roles: [],
        databases: ['Reporting'],
        routine_count: 0,
        object_count: 2,
        permission_count: 2,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/Reporting/svc_legacy',
        custody: null,
      },
      {
        principal: { id: 'dp-role-exec', server_id: 'srv-1', database_id: 'db-1', name: 'rol_ventas_exec', principal_type: 'DATABASE_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: 'CoreERP',
        is_system: false,
        is_role: true,
        member_count: 3,
        access_level: 'execute',
        inherited_roles: [],
        databases: ['CoreERP'],
        routine_count: 4,
        object_count: 0,
        permission_count: 4,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/CoreERP/rol_ventas_exec',
        custody: null,
      },
      {
        principal: { id: 'dp-role-reader', server_id: 'srv-1', database_id: 'db-1', name: 'db_datareader', principal_type: 'DATABASE_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: 'CoreERP',
        is_system: false,
        is_role: true,
        member_count: 5,
        access_level: 'read',
        inherited_roles: [],
        databases: ['CoreERP'],
        routine_count: 0,
        object_count: 0,
        permission_count: 0,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/CoreERP/db_datareader',
        custody: null,
      }
    )

    const wrapper = await mountWith(report)

    // Unified accounts mode: 3 unique accounts (p-ventas, p-bi, merged svc_legacy); roles excluded; 2 duplicates folded.
    expect(rowIds(wrapper)).toEqual(['access-row-p-ventas', 'access-row-p-bi', 'access-row-dp-orphan-1'])
    expect(wrapper.find('[data-testid="access-folded-badge"]').text()).toContain('2')
    expect(wrapper.find('[data-testid="access-count"]').text()).toContain('3')

    // Filtering by DB shows remaining vs total (2 of 3), sorted by effective level on Reporting (write before read).
    await wrapper.find('[data-testid="access-db-select"]').setValue('Reporting')
    expect(rowIds(wrapper)).toEqual(['access-row-dp-orphan-1', 'access-row-p-bi'])
    const filteredText = wrapper.find('[data-testid="access-count"]').text()
    expect(filteredText).toContain('2')
    expect(filteredText).toContain('3')
    await wrapper.find('[data-testid="access-clear-filters"]').trigger('click')

    // Unchecking unify toggle exposes raw DB-level rows.
    await wrapper.find('[data-testid="access-unify-toggle"]').setValue(false)
    expect(rowIds(wrapper)).toEqual([
      'access-row-p-ventas',
      'access-row-p-bi',
      'access-row-dp-ventas-1',
      'access-row-dp-orphan-1',
      'access-row-dp-orphan-2',
    ])
    await wrapper.find('[data-testid="access-unify-toggle"]').setValue(true)

    // Switch to Roles tab -> shows only roles with member count and plain-language meaning for db_datareader.
    await wrapper.get('[data-testid="access-mode-roles"]').trigger('click')
    await flushPromises()
    expect(rowIds(wrapper)).toEqual(['access-row-dp-role-exec', 'access-row-dp-role-reader'])
    expect(wrapper.find('[data-testid="access-row-dp-role-exec"]').text()).toContain('3')
    expect(wrapper.find('[data-testid="access-row-dp-role-reader"]').text()).toContain('SELECT')
  })

  it('filters and drills down in the scalable Access by Database breakdown', async () => {
    const report = makeSampleReport()
    const detail = makeDetail(report)
    detail.database_access = [
      { database_id: 'db-1', database_name: 'CoreERP', access_level: 'write', roles: ['db_datawriter'], permission_count: 5, routine_count: 2, write_permission_count: 2, deny_count: 0 },
      { database_id: 'db-2', database_name: 'Reporting', access_level: 'read', roles: ['db_datareader'], permission_count: 2, routine_count: 0, write_permission_count: 0, deny_count: 0 },
      { database_id: 'db-3', database_name: 'Archive', access_level: 'read', roles: ['db_datareader'], permission_count: 1, routine_count: 0, write_permission_count: 0, deny_count: 0 },
    ]

    const mockApi: Partial<TejonApi> = {
      listServers: vi.fn().mockResolvedValue([
        { id: 'srv-1', name: 'SQL-ERP-PROD', engine: 'mssql', last_scanned_at: '2026-12-09T10:00:00Z' },
      ]),
      getServerAccessGovernance: vi.fn().mockResolvedValue(report),
      getPrincipalAccessDetail: vi.fn().mockResolvedValue(detail),
      eventsOn: vi.fn().mockReturnValue(() => {}),
    }
    setApiOverride(mockApi as TejonApi)
    const wrapper = mount(AccessGovernanceView)
    await flushPromises()

    // Databases tab is active by default and lists all 3 DBs.
    expect(wrapper.find('[data-testid="access-db-row-CoreERP"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-db-row-Reporting"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-db-row-Archive"]').exists()).toBe(true)

    // Filter by level pill "read" -> shows only Reporting and Archive.
    await wrapper.get('[data-testid="access-db-level-read"]').trigger('click')
    expect(wrapper.find('[data-testid="access-db-row-CoreERP"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-db-row-Reporting"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="access-db-row-Archive"]').exists()).toBe(true)

    // Search narrows further to Archive.
    await wrapper.find('[data-testid="access-db-breakdown-search"]').setValue('arch')
    expect(wrapper.find('[data-testid="access-db-row-Reporting"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="access-db-row-Archive"]').exists()).toBe(true)

    // Clear and click CoreERP -> switches to Permissions tab scoped by removable DB chip.
    await wrapper.get('[data-testid="access-db-breakdown-clear"]').trigger('click')
    await wrapper.get('[data-testid="access-db-row-CoreERP"]').trigger('click')
    expect(wrapper.find('[data-testid="access-detail-db-chip"]').text()).toContain('CoreERP')
    expect(wrapper.findAll('[data-testid="access-object-group"]')).toHaveLength(1)

    await wrapper.get('[data-testid="access-clear-detail-db"]').trigger('click')
    expect(wrapper.find('[data-testid="access-detail-db-chip"]').exists()).toBe(false)
  })

  it('F25/F26 keeps PG case-sensitive custody separate and sends _dbuser/_dbrole scope on consolidated saves', async () => {
    const savePrincipalCustody = vi.fn().mockImplementation(async (req) => ({
      assigned_to: req.assigned_to,
      owner_area: req.owner_area,
      ticket_ref: req.ticket_ref,
      granted_at: req.granted_at,
      purpose: req.purpose,
      notes: req.notes,
      updated_at: '2026-12-20T12:00:00Z',
    }))
    const pgReport = makeSampleReport()
    pgReport.engine = 'postgres'
    pgReport.accounts = [
      {
        principal: { id: 'p-upper', server_id: 'srv-1', database_id: '', name: 'Alice', principal_type: 'LOGIN_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{}' },
        database_name: '',
        is_system: false,
        access_level: 'read',
        databases: ['app'],
        inherited_roles: [],
        routine_count: 0,
        object_count: 1,
        permission_count: 1,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/_server/Alice',
        custody: null,
      },
      {
        principal: { id: 'p-lower', server_id: 'srv-1', database_id: '', name: 'alice', principal_type: 'LOGIN_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{}' },
        database_name: '',
        is_system: false,
        access_level: 'write',
        databases: ['app'],
        inherited_roles: [],
        routine_count: 0,
        object_count: 1,
        permission_count: 1,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/_server/alice',
        custody: null,
      },
    ]

    setApiOverride({
      listServers: vi.fn().mockResolvedValue([{ id: 'srv-1', name: 'PG-PROD', engine: 'postgres', last_scanned_at: '2026-12-20T10:00:00Z' }]),
      getServerAccessGovernance: vi.fn().mockResolvedValue(pgReport),
      getPrincipalAccessDetail: vi.fn().mockImplementation(async (_srv, id) => {
        const acc = pgReport.accounts.find((a) => a.principal.id === id)!
        return { account: acc, inherited_roles: [], member_principals: [], database_access: [], routines: [], objects: [], sessions: [] }
      }),
      savePrincipalCustody,
      eventsOn: vi.fn().mockReturnValue(() => {}),
    } as unknown as TejonApi)

    const wrapper = mount(AccessGovernanceView)
    await flushPromises()
    await wrapper.get('[data-testid="access-row-p-upper"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="access-tab-custody"]').trigger('click')
    await wrapper.get('[data-testid="custody-assigned-to"]').setValue('Upper Team')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(savePrincipalCustody).toHaveBeenCalledWith(expect.objectContaining({ database_name: '', principal_name: 'Alice' }))
    expect(wrapper.get('[data-testid="access-row-p-upper"]').text()).toContain('Upper Team')
    expect(wrapper.get('[data-testid="access-row-p-lower"]').text()).not.toContain('Upper Team')
    wrapper.unmount()

    // Consolidated orphan DB users must pass "_dbuser:0x99" (not "").
    const saveOrphan = vi.fn().mockResolvedValue({ assigned_to: 'Orphan Team', updated_at: '2026-12-20T12:00:00Z' })
    const orphanReport = makeSampleReport()
    orphanReport.accounts = [
      {
        principal: { id: 'u1', server_id: 'srv-1', database_id: 'd1', name: 'plain', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{"sid":"0x99"}' },
        database_name: 'D1',
        is_system: false,
        access_level: 'read',
        databases: ['D1'],
        inherited_roles: [],
        routine_count: 0,
        object_count: 1,
        permission_count: 1,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/D1/plain',
      },
      {
        principal: { id: 'u2', server_id: 'srv-1', database_id: 'd2', name: 'plain', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{"sid":"0x99"}' },
        database_name: 'D2',
        is_system: false,
        access_level: 'read',
        databases: ['D2'],
        inherited_roles: [],
        routine_count: 0,
        object_count: 1,
        permission_count: 1,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/D2/plain',
      },
    ]
    setApiOverride({
      listServers: vi.fn().mockResolvedValue([{ id: 'srv-1', name: 'SQL-PROD', engine: 'mssql', last_scanned_at: '2026-12-20T10:00:00Z' }]),
      getServerAccessGovernance: vi.fn().mockResolvedValue(orphanReport),
      getConsolidatedPrincipalAccessDetail: vi.fn().mockResolvedValue({
        account: { ...orphanReport.accounts[0]!, database_name: '_dbuser:0x99', custody_key: 'srv-1/_dbuser:0x99/plain' },
        inherited_roles: [],
        member_principals: [],
        database_access: [],
        routines: [],
        objects: [],
        sessions: [],
      }),
      savePrincipalCustody: saveOrphan,
      eventsOn: vi.fn().mockReturnValue(() => {}),
    } as unknown as TejonApi)
    const w2 = mount(AccessGovernanceView)
    await flushPromises()
    await w2.get('[data-testid="access-row-u1"]').trigger('click')
    await flushPromises()
    await w2.get('[data-testid="access-tab-custody"]').trigger('click')
    await w2.get('[data-testid="custody-assigned-to"]').setValue('Orphan Team')
    await w2.get('form').trigger('submit')
    await flushPromises()
    expect(saveOrphan).toHaveBeenCalledWith(expect.objectContaining({ database_name: '_dbuser:0x99', principal_name: 'plain' }))
    w2.unmount()
  })

  it('G25/G26/G29 renders no_login badge, assumable_roles risk notice, and per-DB level when filtering by DB', async () => {
    const report = makeSampleReport()
    report.accounts = [
      {
        principal: { id: 'p-owner', server_id: 'srv-1', database_id: '', name: 'owner_d1', principal_type: 'SQL_LOGIN', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: '',
        is_system: false,
        access_level: 'admin',
        database_levels: { CoreERP: 'admin', Reporting: 'read' },
        inherited_roles: ['db_owner', 'db_datareader'],
        databases: ['CoreERP', 'Reporting'],
        routine_count: 0,
        object_count: 0,
        permission_count: 0,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/_server/owner_d1',
      },
      {
        principal: { id: 'p-blocked', server_id: 'srv-1', database_id: '', name: 'blocked_u', principal_type: 'SQL_LOGIN', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: '',
        is_system: false,
        login_blocked: true,
        access_level: 'no_login',
        database_levels: { CoreERP: 'no_login' },
        inherited_roles: ['db_datawriter'],
        databases: ['CoreERP'],
        routine_count: 0,
        object_count: 0,
        permission_count: 1,
        deny_count: 1,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/_server/blocked_u',
      },
      {
        principal: { id: 'p-assume', server_id: 'srv-1', database_id: '', name: 'noinh_u', principal_type: 'LOGIN_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '' },
        database_name: '',
        is_system: false,
        access_level: 'none',
        assumable_roles: ['pg_execute_server_program'],
        database_levels: {},
        inherited_roles: [],
        databases: [],
        routine_count: 0,
        object_count: 0,
        permission_count: 0,
        active_session_count: 0,
        observed_apps: [],
        custody_key: 'srv-1/_server/noinh_u',
      },
    ]

    const exportSpy = vi.fn().mockResolvedValue('C:\\Exports\\d2.md')
    setApiOverride({
      listServers: vi.fn().mockResolvedValue([{ id: 'srv-1', name: 'SQL-ERP-PROD', engine: 'mssql', last_scanned_at: '2026-12-09T10:00:00Z' }]),
      getServerAccessGovernance: vi.fn().mockResolvedValue(report),
      getPrincipalAccessDetail: vi.fn().mockImplementation(async (_srv: string, id: string) => ({
        account: report.accounts.find((a) => a.principal.id === id)!,
        inherited_roles: [],
        member_principals: [],
        database_access: [],
        routines: [],
        objects: [],
        sessions: [],
      })),
      saveTextExportFile: exportSpy,
      eventsOn: vi.fn().mockReturnValue(() => {}),
    } as unknown as TejonApi)

    const wrapper = mount(AccessGovernanceView)
    await flushPromises()

    // G25: blocked login badge & notice
    expect(wrapper.get('[data-testid="access-row-p-blocked"]').text()).toMatch(/Sin inicio de sesión|No sign-in/i)
    await wrapper.get('[data-testid="access-row-p-blocked"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="access-no-login-notice"]').exists()).toBe(true)

    // G26: assumable role badge & detail notice
    expect(wrapper.get('[data-testid="access-row-p-assume"]').find('[data-testid="assumable-roles-badge"]').text()).toContain('pg_execute_server_program')
    await wrapper.get('[data-testid="access-row-p-assume"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="access-assumable-roles-notice"]').text()).toContain('pg_execute_server_program')

    // G29: filter by Reporting -> owner_d1 shows read (not admin), header mentions Reporting, export passes Reporting
    await wrapper.get('[data-testid="access-db-select"]').setValue('Reporting')
    await flushPromises()
    expect(wrapper.get('[data-testid="access-row-p-owner"]').text()).toMatch(/Solo lectura|Read-only/i)
    expect(wrapper.find('thead').text()).toContain('Reporting')
    await wrapper.get('[data-testid="access-export-md"]').trigger('click')
    await flushPromises()
    expect(exportSpy).toHaveBeenCalledWith(
      expect.any(String),
      'Markdown (*.md)',
      '*.md',
      expect.stringContaining('Level (Reporting)')
    )
    const mdArg = exportSpy.mock.calls[0]![3] as string
    expect(mdArg).toContain('| read |')
    expect(mdArg).not.toContain('| admin |')
    wrapper.unmount()
  })
})
