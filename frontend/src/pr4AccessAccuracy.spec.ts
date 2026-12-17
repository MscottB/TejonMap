import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import BaselineComparePanel from './components/BaselineComparePanel.vue'
import ExplorerPermissionResultsCard from './components/ExplorerPermissionResultsCard.vue'
import MapQuickPeekModal from './components/MapQuickPeekModal.vue'
import QueryFormModal from './components/QueryFormModal.vue'
import RoutineSourceCard from './components/RoutineSourceCard.vue'
import ScanOptionsModal from './components/ScanOptionsModal.vue'
import AccessGovernanceView from './views/AccessGovernanceView.vue'
import { useI18n } from './i18n'
import { useServersStore } from './stores/servers'
import {
  resetApiOverride,
  setApiOverride,
  type AccessAccountSummary,
  type AccessGovernanceReport,
  type PrincipalAccessDetail,
} from './types/api'
import { createFallbackMockApi } from './types/mockApi'
import { classifyPermissionCategory, permissionCategoryStyle } from './utils/permissionGroups'
import { describeRoleMeaning, unifyAccessPrincipals } from './utils/roleDescriptions'

function deferred<T>() {
  let resolve!: (val: T) => void
  let reject!: (err: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

function makeAccount(overrides: Partial<AccessAccountSummary> & { id: string; name: string; type?: string }): AccessAccountSummary {
  return {
    principal: {
      id: overrides.id,
      server_id: 'srv-1',
      database_id: overrides.database_name ? `db-${overrides.database_name}` : '',
      name: overrides.name,
      principal_type: overrides.type ?? 'SQL_USER',
      is_superuser_or_sysadmin: false,
      is_disabled: false,
      metadata_json: overrides.principal?.metadata_json ?? '',
    },
    database_name: overrides.database_name ?? '',
    is_system: false,
    is_role: overrides.is_role ?? false,
    linked_login_id: overrides.linked_login_id,
    linked_db_user_count: overrides.linked_db_user_count,
    possible_login_id: overrides.possible_login_id,
    possible_login_name: overrides.possible_login_name,
    access_level: overrides.access_level ?? 'read',
    inherited_roles: [],
    databases: overrides.database_name ? [overrides.database_name] : [],
    routine_count: 0,
    object_count: 0,
    permission_count: 1,
    active_session_count: 0,
    observed_apps: [],
    custody_key: overrides.custody_key ?? `srv-1/${overrides.database_name || '_server'}/${overrides.name}`,
    custody: overrides.custody ?? null,
    custody_inherited: overrides.custody_inherited,
    custody_source_key: overrides.custody_source_key,
    custody_source_database: overrides.custody_source_database,
    custody_source_principal: overrides.custody_source_principal,
  }
}

describe('PR 4 Access Accuracy (N1, N2, N3, N4, N5, N9, N11, N12, D20)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('N1 & N2: unifyAccessPrincipals uses only linked_login_id, separates type/SID, and is case-sensitive outside MSSQL', () => {
    const accounts: AccessAccountSummary[] = [
      makeAccount({ id: 'l-ana', name: 'Ana', type: 'SQL_LOGIN' }),
      // Unlinked same-name WINDOWS_USER must NOT be folded!
      makeAccount({ id: 'u-ana-win', name: 'ana', type: 'WINDOWS_USER', database_name: 'ERP', principal: { id: 'u-ana-win', server_id: 'srv-1', database_id: 'db-ERP', name: 'ana', principal_type: 'WINDOWS_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{"sid":"0xBB"}' } }),
      // Linked different-name DB user MUST be folded into l-ana!
      makeAccount({ id: 'u-alias', name: 'erp_alias', type: 'SQL_USER', database_name: 'ERP', linked_login_id: 'l-ana' }),
      // Two orphan DB users with same name but different SIDs must NOT merge!
      makeAccount({ id: 'u-orph-1', name: 'svc_x', type: 'SQL_USER', database_name: 'DB1', principal: { id: 'u-orph-1', server_id: 'srv-1', database_id: 'db-DB1', name: 'svc_x', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{"sid":"0x01"}' } }),
      makeAccount({ id: 'u-orph-2', name: 'svc_x', type: 'SQL_USER', database_name: 'DB2', principal: { id: 'u-orph-2', server_id: 'srv-1', database_id: 'db-DB2', name: 'svc_x', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{"sid":"0x02"}' } }),
    ]

    const res = unifyAccessPrincipals(accounts, 'accounts', true, 'mssql')
    const ids = res.rows.map((r) => r.summary.principal.id)
    expect(ids).toContain('l-ana')
    expect(ids).toContain('u-ana-win')
    expect(ids).not.toContain('u-alias')
    expect(ids).toContain('u-orph-1')
    expect(ids).toContain('u-orph-2')

    // Case-sensitive outside MSSQL (PostgreSQL): "AppRole" and "approle" stay distinct!
    const pgRoles: AccessAccountSummary[] = [
      makeAccount({ id: 'r-1', name: 'AppRole', type: 'GROUP_ROLE', is_role: true, database_name: 'db1' }),
      makeAccount({ id: 'r-2', name: 'approle', type: 'GROUP_ROLE', is_role: true, database_name: 'db2' }),
    ]
    const pgRes = unifyAccessPrincipals(pgRoles, 'roles', true, 'postgres')
    expect(pgRes.rows).toHaveLength(2)
  })

  it('N4: classifies all 14 elevated/special permissions accurately and uses unclassified fallback for unknowns', () => {
    const { t } = useI18n()
    for (const p of [
      'FILE',
      'RELOAD',
      'PROXY',
      'SET_USER_ID',
      'SYSTEM_USER',
      'REPLICATION SLAVE',
      'ADMINISTER BULK OPERATIONS',
      'BACKUP DATABASE',
      'CONNECT ANY DATABASE',
      'EXECUTE ANY EXTERNAL SCRIPT',
      'BACKUP_ADMIN',
    ]) {
      expect(classifyPermissionCategory('GRANT', p), p).toBe('admin')
    }
    expect(classifyPermissionCategory('GRANT', 'MAINTAIN')).toBe('write')
    for (const p of ['SELECT ALL USER SECURABLES', 'UNMASK', 'REPLICATION CLIENT']) {
      expect(classifyPermissionCategory('GRANT', p), p).toBe('read')
    }
    expect(classifyPermissionCategory('GRANT', 'CONNECT')).toBe('basic')
    expect(classifyPermissionCategory('GRANT', 'USAGE')).toBe('basic')
    expect(classifyPermissionCategory('GRANT', 'UNKNOWN_VENDOR_PRIV')).toBe('other')
    const otherCopy = t(permissionCategoryStyle('other').meaningKey).toLowerCase()
    expect(otherCopy).toContain('no clasificado')
  })

  it('N11: describeRoleMeaning respects engine + scope, blocks prototype keys, and warns of escalation on securityadmin', () => {
    const { t } = useI18n()
    expect(describeRoleMeaning('sysadmin', t, 'mssql', 'server')).toBeTruthy()
    expect(describeRoleMeaning('sysadmin', t, 'mssql', 'database')).toBeNull()
    expect(describeRoleMeaning('sysadmin', t, 'postgres', 'server')).toBeNull()
    expect(describeRoleMeaning('db_owner', t, 'mysql', 'database')).toBeNull()
    expect(describeRoleMeaning('toString', t, 'mssql', 'server')).toBeNull()
    expect(describeRoleMeaning('constructor', t, 'postgres', 'server')).toBeNull()
    expect(describeRoleMeaning('securityadmin', t, 'mssql', 'server')?.toLowerCase()).toContain('escalar')
    expect(describeRoleMeaning('db_securityadmin', t, 'mssql', 'database')?.toLowerCase()).toContain('escalar')
  })

  it('N3: ExplorerPermissionResultsCard never hides DENY past row 200 in grouped or table views', async () => {
    const perms = Array.from({ length: 220 }, (_, i) => ({
      id: `p-${i}`,
      server_id: 'srv-1',
      database_id: 'db-1',
      principal_id: 'u-1',
      scope_type: 'OBJECT_OR_COLUMN',
      object_name: `dbo.Table_${i}`,
      permission_name: 'SELECT',
      state: 'GRANT',
    }))
    perms.push({
      id: 'p-deny-late',
      server_id: 'srv-1',
      database_id: 'db-1',
      principal_id: 'u-1',
      scope_type: 'COLUMN',
      object_name: 'dbo.Personas.rut',
      permission_name: 'SELECT',
      state: 'DENY',
    })

    const wrapper = mount(ExplorerPermissionResultsCard, {
      props: {
        engine: 'mssql',
        targetAccess: null,
        principalAccess: {
          principal: {
            id: 'u-1',
            server_id: 'srv-1',
            database_id: 'db-1',
            name: 'app_user',
            principal_type: 'SQL_USER',
            is_superuser_or_sysadmin: false,
            is_disabled: false,
            metadata_json: '',
          },
          inherited_roles: [],
          permissions: perms,
        },
      },
    })
    await flushPromises()

    // Grouped view: late DENY row is visible immediately AND read group shows full total 220 + per-group show more.
    expect(wrapper.text()).toContain('dbo.Personas.rut')
    expect(wrapper.text()).toContain('220')
    expect(wrapper.find('[data-testid="permission-group-more-read"]').exists()).toBe(true)

    // Flat table view: late DENY row is hoisted to top and visible on page 1!
    await wrapper.find('[data-testid="permission-view-table"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('dbo.Personas.rut')
  })

  it('N5: all 5 silent-catch components surface errors with Retry buttons instead of empty states', async () => {
    const errApi = {
      ...createFallbackMockApi(),
      queryTargetAccess: vi.fn().mockRejectedValue(new Error('access query failed')),
      listServerDatabases: vi.fn().mockRejectedValue(new Error('db list failed')),
      getObjectDetail: vi.fn().mockResolvedValue({
        server: { id: 'srv-1', name: 'SQL-1', engine: 'mssql' },
        database: { id: 'db-1', name: 'ERP' },
        object: { id: 'obj-1', database_id: 'db-1', schema_name: 'dbo', name: 'Orders', object_type: 'table', row_estimate: 0, description: '', is_encrypted: false, metadata_json: '', content_hash: '', last_seen_at: '' },
        columns: [],
        foreign_keys: [],
        referencing_routines: [],
        annotations: [],
      }),
    }
    setApiOverride(errApi)

    // 1. RoutineSourceCard
    const rtCard = mount(RoutineSourceCard, {
      props: {
        serverId: 'srv-1',
        databaseName: 'ERP',
        routine: { id: 'rt-1', database_id: 'db-1', schema_name: 'dbo', name: 'sp_Test', routine_type: 'PROCEDURE', signature: '', description: '', definition: 'SELECT 1', is_encrypted: false, content_hash: '', last_seen_at: '' },
      },
    })
    await flushPromises()
    expect(rtCard.find('[data-testid="routine-access-error"]').exists()).toBe(true)
    expect(rtCard.find('[data-testid="routine-access-retry"]').exists()).toBe(true)

    // 2. MapQuickPeekModal
    const peek = mount(MapQuickPeekModal, {
      props: {
        open: true,
        target: { kind: 'object', id: 'obj-1', label: 'dbo.Orders', serverId: 'srv-1', databaseName: 'ERP' },
      },
    })
    await flushPromises()
    const accessTabBtn = peek.findAll('button').find((b) => b.text().includes('Acceso') || b.text().includes('Access'))
    expect(accessTabBtn).toBeTruthy()
    await accessTabBtn!.trigger('click')
    await flushPromises()
    expect(peek.find('[data-testid="quick-peek-access-error"]').exists()).toBe(true)
    expect(peek.find('[data-testid="quick-peek-access-retry"]').exists()).toBe(true)

    // 3. QueryFormModal
    const qForm = mount(QueryFormModal, {
      props: {
        open: true,
        editing: null,
        draft: null,
        existingGroups: [],
        existingTags: [],
        servers: [{ id: 'srv-1', name: 'SQL-1', engine: 'mssql', host: '10.0.0.1', port: 1433, auth_mode: 'sql', username: 'ro', tls_mode: 'true', trust_server_cert: false, save_password: false, has_saved_password: false, ro_override_allowed: false, last_audit_status: 'green', last_audit_json: '', last_scanned_at: '', engine_version: '', engine_major_version: 16, engine_edition: '', instance_name: '', default_db: 'master', database_count: 0, scanning: false }],
        saving: false,
        error: null,
      },
    })
    await flushPromises()
    expect(qForm.find('[data-testid="query-db-load-error"]').exists()).toBe(true)
    expect(qForm.find('[data-testid="query-db-load-retry"]').exists()).toBe(true)

    // 4. BaselineComparePanel (must show error AND not poison cache so retry works!)
    const compare = mount(BaselineComparePanel, {
      props: {
        servers: [{ id: 'srv-1', name: 'SQL-1', engine: 'mssql', host: '10.0.0.1', port: 1433, auth_mode: 'sql', username: 'ro', tls_mode: 'true', trust_server_cert: false, save_password: false, has_saved_password: false, ro_override_allowed: false, last_audit_status: 'green', last_audit_json: '', last_scanned_at: '', engine_version: '', engine_major_version: 16, engine_edition: '', instance_name: '', default_db: 'master', database_count: 0, scanning: false }],
        baselines: [],
        loading: false,
      },
    })
    await flushPromises()
    await compare.find('[data-testid="compare-left-kind-current"]').trigger('click')
    await compare.find('[data-testid="compare-left-server"]').setValue('srv-1')
    await flushPromises()
    expect(compare.find('[data-testid="compare-left-db-error"]').exists()).toBe(true)
    expect(compare.find('[data-testid="compare-left-db-retry"]').exists()).toBe(true)

    // 5. ScanOptionsModal (error MUST be visible even when catalogDBs is empty!)
    const scanOpts = mount(ScanOptionsModal, {
      props: {
        open: false,
        ephemeralPassword: '',
        server: { id: 'srv-1', name: 'SQL-1', engine: 'mssql', host: '10.0.0.1', port: 1433, auth_mode: 'sql', username: 'ro', tls_mode: 'true', trust_server_cert: false, save_password: false, has_saved_password: false, ro_override_allowed: false, last_audit_status: 'green', last_audit_json: '', last_scanned_at: '', engine_version: '', engine_major_version: 16, engine_edition: '', instance_name: '', default_db: 'master', database_count: 0, scanning: false },
      },
    })
    await scanOpts.setProps({ open: true })
    await flushPromises()
    expect(scanOpts.find('[data-testid="scan-opts-db-error"]').exists()).toBe(true)
    expect(scanOpts.find('[data-testid="scan-opts-db-retry"]').exists()).toBe(true)
  })

  it('N9, N12 & D20: AccessGovernanceView confirms inherited custody clear, guards slow custody save race, and reloads on catalogVersion', async () => {
    const accA = makeAccount({
      id: 'l-a',
      name: 'login_a',
      type: 'SQL_LOGIN',
      custody: { assigned_to: 'Team A' },
      custody_inherited: true,
      custody_source_key: 'srv-1/CoreERP/login_a',
      custody_source_database: 'CoreERP',
      custody_source_principal: 'login_a',
    })
    const accB = makeAccount({
      id: 'l-b',
      name: 'login_b',
      type: 'SQL_LOGIN',
      possible_login_id: 'l-a',
      possible_login_name: 'login_a',
      database_name: 'LegacyDB',
      custody: null,
    })
    const report: AccessGovernanceReport = {
      server_id: 'srv-1',
      server_name: 'SQL-1',
      engine: 'mssql',
      visibility: { level: 'full', can_scan_principals: true, can_scan_permissions: true, can_scan_sessions: true, last_scanned_at: '2026-12-16T10:00:00Z', limitations: [], warnings: [] },
      summary: { total_accounts: 2, total_roles: 0, duplicate_rows: 0, system_principals: 0, admin_accounts: 0, write_accounts: 0, execute_accounts: 0, read_only_accounts: 2, disabled_accounts: 0, documented_accounts: 1, undocumented_accounts: 1 },
      databases: [],
      accounts: [accA, accB],
    }
    const detailOf = (acc: AccessAccountSummary): PrincipalAccessDetail => ({
      account: acc,
      inherited_roles: [],
      member_principals: [],
      database_access: [],
      routines: [],
      objects: [],
      sessions: [],
    })

    const saveDef = deferred<{ assigned_to: string }>()
    const getServerAccessGovernance = vi.fn().mockResolvedValue(report)
    const savePrincipalCustody = vi.fn().mockImplementation(() => saveDef.promise)

    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn().mockResolvedValue([
        { id: 'srv-1', name: 'SQL-1', engine: 'mssql', host: '10.0.0.1', port: 1433, auth_mode: 'sql', username: 'ro', tls_mode: 'true', trust_server_cert: false, save_password: false, has_saved_password: false, ro_override_allowed: false, last_audit_status: 'green', last_scanned_at: '2026-12-16T10:00:00Z', engine_version: '16', engine_major_version: 16, engine_edition: '', instance_name: '', default_db: 'master' },
      ]),
      getServerAccessGovernance,
      getPrincipalAccessDetail: vi.fn().mockImplementation((_srv: string, id: string) => Promise.resolve(detailOf(id === 'l-a' ? accA : accB))),
      savePrincipalCustody,
    })

    const wrapper = mount(AccessGovernanceView)
    await flushPromises()

    // N1 UI: possible-same-login badge visible for legacy unlinked DB user.
    expect(wrapper.find('[data-testid="possible-same-login-badge"]').exists()).toBe(true)

    // N9 UI: open Custody tab on l-a -> shows inherited notice & Clear opens ConfirmDialog sending clear_source_key!
    await wrapper.find('[data-testid="access-tab-custody"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="custody-inherited-notice"]').exists()).toBe(true)

    await wrapper.find('[data-testid="custody-clear-btn"]').trigger('click')
    await flushPromises()
    expect(savePrincipalCustody).not.toHaveBeenCalled()
    await wrapper.find('[data-testid="confirm-dialog-confirm"]').trigger('click')
    expect(savePrincipalCustody).toHaveBeenCalledWith(
      expect.objectContaining({
        server_id: 'srv-1',
        principal_name: 'login_a',
        clear_source_key: 'srv-1/CoreERP/login_a',
      })
    )

    // N12: switch to l-b BEFORE slow save resolves -> resolving l-a's save must NOT overwrite l-b!
    await wrapper.find('[data-testid="access-row-l-b"]').trigger('click')
    await flushPromises()
    saveDef.resolve({ assigned_to: '' })
    await flushPromises()
    expect(wrapper.find('[data-testid="custody-inherited-notice"]').exists()).toBe(false)

    // D20: bumping serversStore.catalogVersion reloads the governance report automatically!
    const callsBefore = getServerAccessGovernance.mock.calls.length
    const serversStore = useServersStore()
    serversStore.catalogVersion += 1
    await flushPromises()
    expect(getServerAccessGovernance.mock.calls.length).toBeGreaterThan(callsBefore)
  })
})
