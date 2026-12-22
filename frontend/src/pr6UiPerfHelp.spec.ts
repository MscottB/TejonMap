import fs from 'node:fs'
import path from 'node:path'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ApplicationAssetPickerModal from './components/ApplicationAssetPickerModal.vue'
import ApplicationCoveragePanel from './components/ApplicationCoveragePanel.vue'
import ApplicationFormModal from './components/ApplicationFormModal.vue'
import AuditResultPanel from './components/AuditResultPanel.vue'
import BaselineCreateModal from './components/BaselineCreateModal.vue'
import BaselineDiffReport from './components/BaselineDiffReport.vue'
import BaselineEditModal from './components/BaselineEditModal.vue'
import BaselineInspector from './components/BaselineInspector.vue'
import ExplorerBookmarksPanel from './components/ExplorerBookmarksPanel.vue'
import ExplorerObjectDetailCard from './components/ExplorerObjectDetailCard.vue'
import LogbookDatabaseOverview from './components/LogbookDatabaseOverview.vue'
import LogbookInspectorPanel from './components/LogbookInspectorPanel.vue'
import LogbookTreePanel from './components/LogbookTreePanel.vue'
import MapQuickPeekModal from './components/MapQuickPeekModal.vue'
import PermissionLensPanel from './components/PermissionLensPanel.vue'
import ScanOptionsModal from './components/ScanOptionsModal.vue'
import { useContextPreview } from './composables/useContextPreview'
import { useI18n } from './i18n'
import { en } from './i18n/locales/en'
import { es } from './i18n/locales/es'
import { useContextBasketStore } from './stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
  type ApplicationRecord,
  type BaselineDetail,
  type DatabaseRecord,
  type DBObjectRecord,
  type DiffReport,
  type PrincipalRecord,
  type ServerView,
} from './types/api'
import { createFallbackMockApi } from './types/mockApi'
import { formatLocalDateTime } from './utils/dateFormat'
import AccessGovernanceView from './views/AccessGovernanceView.vue'
import ApplicationsView from './views/ApplicationsView.vue'
import ExplorerView from './views/ExplorerView.vue'
import HelpView from './views/HelpView.vue'
import HistoryView from './views/HistoryView.vue'

function makeServer(id = 's1', name = 'SRV1'): ServerView {
  return {
    id,
    name,
    engine: 'mssql',
    engine_version: '16.0',
    engine_major_version: 16,
    engine_edition: '',
    host: '10.0.0.1',
    port: 1433,
    instance_name: '',
    default_db: 'master',
    auth_mode: 'sql',
    username: 'tejonmap_ro',
    tls_mode: 'true',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    last_audit_status: 'green',
    last_audit_json: '',
    last_scanned_at: '2026-12-07T14:20:00Z',
    database_count: 1,
    scanning: false,
    ro_override_allowed: false,
  }
}

function makeDb(id = 'db1', serverId = 's1', name = 'Ventas'): DatabaseRecord {
  return {
    id,
    server_id: serverId,
    name,
    state: 'ONLINE',
    accessible: true,
    owner: '',
    collation: '',
    size_mb: 10,
    metadata_json: '',
    last_seen_at: '',
  }
}

describe('PR 6 UI, Performance, A11y, Help & Site (D27-D29, C1-C10, N15-N16)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    const { setLocale } = useI18n()
    setLocale('es')
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
    vi.restoreAllMocks()
  })

  it('D27: LogbookTreePanel paginates 10,000 objects at 200 per section with show-more button', async () => {
    const srv = makeServer()
    const db = makeDb()
    const objects: DBObjectRecord[] = Array.from({ length: 10000 }, (_, i) => ({
      id: `obj-${i}`,
      database_id: db.id,
      schema_name: 'dbo',
      name: `Table_${i}`,
      object_type: 'table',
      row_estimate: 0,
      description: '',
      metadata_json: '',
      parent_object_id: '',
      is_encrypted: false,
      content_hash: '',
      last_seen_at: '',
    }))
    const wrapper = mount(LogbookTreePanel, {
      props: {
        servers: [srv],
        databasesByServer: { [srv.id]: [db] },
        catalogByDb: { [db.id]: { database: db, objects, routines: [] } },
        columnsByObj: {},
        annotations: [],
        bookmarks: [],
        dependencies: [],
        expandedServers: { [srv.id]: true },
        expandedDbs: { [db.id]: true },
        expandedObjs: {},
        loading: false,
        loadingDbs: {},
        loadingObjs: {},
        selectedKey: '',
      },
    })
    expect(wrapper.findAll('[data-testid^="logbook-node-object-"]')).toHaveLength(200)
    const moreBtn = wrapper.get(`[data-testid="logbook-more-tables-${db.id}"]`)
    await moreBtn.trigger('click')
    expect(wrapper.findAll('[data-testid^="logbook-node-object-"]')).toHaveLength(400)
    wrapper.unmount()
  })

  it('D27: PermissionLensPanel paginates 12,000 principals at 200 per section with show-more button', async () => {
    const principals: PrincipalRecord[] = Array.from({ length: 12000 }, (_, i) => ({
      id: `p-${i}`,
      server_id: 's1',
      database_id: '',
      name: `user_${i}`,
      principal_type: 'SQL_LOGIN',
      is_disabled: false,
      is_superuser_or_sysadmin: false,
      metadata_json: '',
    }))
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer()]),
      listPrincipals: vi.fn(async () => principals),
    })
    const wrapper = mount(PermissionLensPanel)
    await flushPromises()
    expect(wrapper.findAll('[data-testid^="principal-option-"]')).toHaveLength(200)
    await wrapper.get('[data-testid="lens-more-accounts"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="principal-option-"]')).toHaveLength(400)
    wrapper.unmount()
  })

  it('D28 & C4: formats dates locally instead of raw RFC3339 UTC in ExplorerObjectDetailCard and AccessGovernanceView', async () => {
    const rawIso = '2026-12-07T14:20:00Z'
    const formatted = formatLocalDateTime(rawIso, 'es')

    const objWrapper = mount(ExplorerObjectDetailCard, {
      props: {
        detail: {
          object: {
            id: 'o1', database_id: 'db1', schema_name: 'dbo', name: 'Orders',
            object_type: 'table', row_estimate: 10, description: '', metadata_json: '', parent_object_id: '',
            is_encrypted: false, content_hash: '', last_seen_at: '',
          },
          database: makeDb(),
          server: makeServer(),
          columns: [],
          foreign_keys: [],
          annotations: [],
          usage_captured: true,
          usage: {
            id: 'u1', server_id: 's1', scope: 'table', database_name: 'Ventas', schema_name: 'dbo', object_name: 'Orders',
            last_write_at: rawIso, last_read_at: '', ddl_modified_at: '', created_at: rawIso,
            read_ops: 10, write_ops: 2, stats_since: rawIso, captured_at: rawIso,
          },
          usage_stats_since: rawIso,
        },
        qualifiedObjectName: 'dbo.Orders',
        bookmark: null,
      },
    })
    expect(objWrapper.text()).toContain(formatted)
    expect(objWrapper.text()).not.toContain(rawIso)
    objWrapper.unmount()

    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer()]),
      getServerAccessGovernance: vi.fn(async () => ({
        server_id: 's1',
        server_name: 'SRV1',
        engine: 'mssql',
        visibility: {
          level: 'full' as const,
          last_scanned_at: rawIso,
          can_scan_principals: true,
          can_scan_permissions: true,
          can_scan_sessions: true,
          limitations: [],
          warnings: [],
        },
        summary: {
          total_accounts: 0, system_principals: 0, admin_accounts: 0, write_accounts: 0, execute_accounts: 0,
          read_accounts: 0, undocumented_accounts: 0, disabled_accounts: 0, active_sessions_count: 0,
        } as never,
        databases: [makeDb()],
        accounts: [],
      }) as never),
    })
    const accessWrapper = mount(AccessGovernanceView)
    await flushPromises()
    expect(accessWrapper.text()).toContain(formatted)
    expect(accessWrapper.text()).not.toContain(rawIso)
    accessWrapper.unmount()
  })

  it('D29: icon-only buttons have aria-label and title (app delete, baseline delete, copy script)', async () => {
    const appRec: ApplicationRecord = {
      id: 'app-1', name: 'ERP', slug: 'erp', kind: 'application', environment: 'prod',
      criticality: 'high', lifecycle: 'active', owner: '', repo_url: '', tags: [], notes: '',
      asset_count: 0, created_at: '', updated_at: '',
    }
    setApiOverride({
      ...createFallbackMockApi(),
      listApplications: vi.fn(async () => [appRec]),
      getApplicationDetail: vi.fn(async () => ({
        application: appRec,
        assets: [],
        summary: {
          total_assets: 0, server_count: 0, database_count: 0, object_count: 0, routine_count: 0,
          principal_count: 0, external_count: 0, shared_asset_count: 0, unresolved_count: 0,
        },
      })),
      listServers: vi.fn(async () => [makeServer()]),
      listDatabaseBaselines: vi.fn(async () => [{
        id: 'bl-1', server_id: 's1', server_name: 'SRV1', engine: 'mssql', database_id: 'db1', database_name: 'Ventas',
        label: 'Base 1', category: 'manual', notes: '', created_at: '2026-12-10T10:00:00Z',
        schema_hash: 'abc', content_hash: 'def', payload_bytes: 100,
        summary: { tables: 1, views: 0, columns: 1, foreign_keys: 0, routines: 0, permissions: 0, role_memberships: 0, annotations: 0, uncompressed_bytes: 100 },
      }]),
    })

    const appWrapper = mount(ApplicationsView)
    await flushPromises()
    const delAppBtn = appWrapper.get('[data-testid="app-delete-btn"]')
    expect(delAppBtn.attributes('aria-label')).toBeTruthy()
    expect(delAppBtn.attributes('title')).toBeTruthy()
    appWrapper.unmount()

    const histWrapper = mount(HistoryView)
    await flushPromises()
    const delBlBtn = histWrapper.get('[data-testid="baseline-delete-bl-1"]')
    expect(delBlBtn.attributes('aria-label')).toBeTruthy()
    expect(delBlBtn.attributes('title')).toBeTruthy()
    histWrapper.unmount()

    const auditWrapper = mount(AuditResultPanel, {
      props: {
        serverId: 's1',
        status: 'amber',
        report: null,
        scriptText: 'CREATE LOGIN tejonmap_ro;',
        roOverrideAllowed: false,
      },
    })
    const copyBtn = auditWrapper.get('[data-testid="copy-script-s1"]')
    expect(copyBtn.attributes('aria-label')).toBeTruthy()
    expect(copyBtn.attributes('title')).toBeTruthy()
    auditWrapper.unmount()
  })

  it('C1 & N15: modals close on Escape via useModalA11y and BookmarksPanel exposes aria-expanded/aria-label', async () => {
    const modals = [
      mount(ApplicationFormModal, { props: { open: true, initial: null }, attachTo: document.body }),
      mount(ApplicationAssetPickerModal, { props: { open: true, applicationId: 'a1', applicationName: 'ERP', servers: [], existingAssets: [] }, attachTo: document.body }),
      mount(BaselineCreateModal, { props: { open: true, servers: [makeServer()] }, attachTo: document.body }),
      mount(BaselineEditModal, {
        props: {
          baseline: {
            id: 'bl-1', server_id: 's1', server_name: 'SRV1', engine: 'mssql', database_id: 'db1', database_name: 'Ventas',
            label: 'Base 1', category: 'manual', notes: '', created_at: '2026-12-10T10:00:00Z',
            schema_hash: 'abc', content_hash: 'def', payload_bytes: 100,
            summary: { tables: 1, views: 0, columns: 1, foreign_keys: 0, routines: 0, permissions: 0, role_memberships: 0, annotations: 0, uncompressed_bytes: 100 },
          },
        },
        attachTo: document.body,
      }),
      mount(ScanOptionsModal, { props: { open: true, server: makeServer(), ephemeralPassword: '' }, attachTo: document.body }),
      mount(MapQuickPeekModal, {
        props: {
          open: true,
          target: { kind: 'object', id: 'o1', label: 'dbo.Orders', serverId: 's1', databaseId: 'db1', databaseName: 'Ventas' },
        },
        attachTo: document.body,
      }),
    ]
    await flushPromises()
    // Each modal is on the LIFO stack; dispatch Escape once per modal from top to bottom
    for (let i = modals.length - 1; i >= 0; i--) {
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      expect(modals[i]!.emitted('close')).toBeTruthy()
      modals[i]!.unmount()
    }

    const bmWrapper = mount(ExplorerBookmarksPanel, {
      props: {
        bookmarks: [
          {
            id: 'b1', target_kind: 'object', target_id: 'o1', server_id: 's1', database_id: 'db1',
            label: 'dbo.Orders', group_name: 'Core', tags: ['marker:critical'],
            is_favorite: false, recommended_account: '', notes: '', created_at: '', updated_at: '',
          },
        ],
      },
    })
    const toggle = bmWrapper.get('[data-testid="bookmark-group-toggle-core"]')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    bmWrapper.unmount()
  })

  it('C2: site/styles.css hides header download & GitHub controls on narrow screens and both HTML pages include mobile drawer links', () => {
    const repoRoot = path.resolve(__dirname, '..', '..')
    const css = fs.readFileSync(path.join(repoRoot, 'site', 'styles.css'), 'utf8')
    const indexHtml = fs.readFileSync(path.join(repoRoot, 'site', 'index.html'), 'utf8')
    const ayudaHtml = fs.readFileSync(path.join(repoRoot, 'site', 'ayuda.html'), 'utf8')
    expect(css).toContain('.header-controls #github-repo-link')
    expect(css).toContain('.header-controls #header-download-link')
    expect(indexHtml).toContain('id="mobile-nav-panel"')
    expect(indexHtml).toContain('data-release-href="latest" data-i18n="nav.downloadBtn"')
    expect(ayudaHtml).toContain('id="mobile-nav-panel"')
    expect(ayudaHtml).toContain('data-release-href="latest" data-i18n="nav.downloadBtn"')
  })

  it('C3 & C5: translates criticality/roles and renders show-more / +N overflow instead of silent cuts', async () => {
    const report: DiffReport = {
      left: { kind: 'baseline', id: 'b1', label: 'A', server_name: 'S', engine: 'mssql', database_name: 'ERP', captured_at: '2026-12-16T00:00:00Z', schema_hash: 'h1' },
      right: { kind: 'current_db', id: 'd1', label: 'B', server_name: 'S', engine: 'mssql', database_name: 'ERP', captured_at: '2026-12-17T00:00:00Z', schema_hash: 'h2' },
      options: { ignore_whitespace: true, ignore_comments: true, ignore_schema: false, normalize_self_db_name: false, include_permissions: true },
      generated_at: '2026-12-17T00:00:00Z',
      summary: {
        total_changes: 60, breaking_count: 60, warning_count: 0, info_count: 0,
        objects_added: 0, objects_removed: 0, objects_modified: 0, objects_unchanged: 0,
        columns_added: 0, columns_removed: 0, columns_modified: 0,
        foreign_keys_added: 0, foreign_keys_removed: 55,
        routines_added: 0, routines_removed: 55, routines_modified: 0, routines_unchanged: 0,
        permissions_added: 0, permissions_removed: 55, permissions_modified: 0,
        memberships_added: 0, memberships_removed: 55,
        same_schema_hash: false, cross_database: false, cross_engine: false,
      },
      objects: [],
      foreign_keys: Array.from({ length: 55 }, (_, i) => ({
        key: `fk_${i}`, constraint_name: `FK_${i}`, src_table: 'dbo.A', src_column: 'id', dst_table: 'dbo.B', dst_column: 'id',
        change: 'removed', severity: 'breaking',
      })),
      routines: Array.from({ length: 55 }, (_, i) => ({
        key: `dbo.sp_${i}`, schema_name: 'dbo', name: `sp_${i}`, routine_type: 'procedure', change: 'removed', severity: 'breaking',
        reasons: [], added_lines: 0, removed_lines: 1, hunks: [], diff_truncated: false,
      })),
      permissions: Array.from({ length: 55 }, (_, i) => ({
        principal_name: `u_${i}`, principal_type: 'SQL_USER', scope_type: 'OBJECT', object_name: 'dbo.T', permission_name: 'SELECT',
        change: 'removed', severity: 'breaking', state_before: 'GRANT', state_after: '',
      })),
      role_memberships: Array.from({ length: 55 }, (_, i) => ({
        member_name: `u_${i}`, role_name: 'db_owner', scope: 'database', change: 'removed', severity: 'breaking',
      })),
      impacted_apps: [{ id: 'a1', name: 'ERP', kind: 'application', criticality: 'critical', match_scope: 'direct', matched_assets: ['dbo.T'], breaking_hits: 1, warning_hits: 0, info_hits: 0 }],
      notes: [],
    }
    const diffWrapper = mount(BaselineDiffReport, { props: { report } })
    expect(diffWrapper.text()).toContain('Crítica')
    expect(diffWrapper.text()).not.toContain('CRITICAL')

    await diffWrapper.get('[data-testid="diff-tab-fks"]').trigger('click')
    expect(diffWrapper.find('[data-testid="diff-more-fks"]').exists()).toBe(true)
    await diffWrapper.get('[data-testid="diff-tab-routines"]').trigger('click')
    expect(diffWrapper.find('[data-testid="diff-more-routines"]').exists()).toBe(true)
    await diffWrapper.get('[data-testid="diff-tab-permissions"]').trigger('click')
    expect(diffWrapper.find('[data-testid="diff-more-permissions"]').exists()).toBe(true)
    expect(diffWrapper.find('[data-testid="diff-more-memberships"]').exists()).toBe(true)
    diffWrapper.unmount()

    const covWrapper = mount(ApplicationCoveragePanel, {
      props: {
        report: {
          total_applications: 2, total_mapped_assets: 1, shared_assets_count: 1, total_user_databases: 1, mapped_user_databases: 1,
          shared_assets: [{
            asset_kind: 'table', asset_key: 's1/db/dbo.T', display_name: 'dbo.T', server_name: 'S1', database_name: 'DB',
            resolved: true,
            applications: [{ id: 'a1', name: 'ERP', criticality: 'high', usage_role: 'read_write' }],
          }],
          unmapped_databases: [],
        } as never,
        applications: [],
        loading: false,
      },
    })
    expect(covWrapper.text()).toContain('Lectura / Escritura')
    expect(covWrapper.text()).not.toContain('read_write')
    covWrapper.unmount()

    const detail: BaselineDetail = {
      baseline: {
        id: 'bl-1', server_id: 's1', server_name: 'S1', engine: 'mssql', database_id: 'db1', database_name: 'Ventas',
        label: 'B1', category: 'manual', notes: '', created_at: '2026-12-10T10:00:00Z',
        schema_hash: 'a', content_hash: 'b', payload_bytes: 100,
        summary: { tables: 0, views: 0, columns: 0, foreign_keys: 0, routines: 0, permissions: 105, role_memberships: 105, annotations: 105, uncompressed_bytes: 100 },
      },
      payload: {
        schema_version: 1, captured_at: '2026-12-10T10:00:00Z', server_name: 'S1', engine: 'mssql', database_name: 'Ventas', size_mb: 1,
        objects: [], foreign_keys: [], routines: [],
        permissions: Array.from({ length: 105 }, (_, i) => ({
          principal_name: `u_${i}`, principal_type: 'SQL_USER', scope_type: 'OBJECT', object_name: 'dbo.T', permission_name: 'SELECT', state: 'GRANT',
        })),
        role_memberships: Array.from({ length: 105 }, (_, i) => ({
          member_name: `u_${i}`, role_name: 'db_datareader', scope: 'database',
        })),
        annotations: Array.from({ length: 105 }, (_, i) => ({
          target_kind: 'object', target_key: `s1/Ventas/dbo.T${i}`, relative_key: `dbo.T${i}`, notes: 'nota', source: 'human',
        })),
      },
    }
    const inspWrapper = mount(BaselineInspector, { props: { detail } })
    await inspWrapper.get('[data-testid="inspector-tab-permissions"]').trigger('click')
    expect(inspWrapper.find('[data-testid="inspector-more-permissions"]').exists()).toBe(true)
    expect(inspWrapper.find('[data-testid="inspector-more-memberships"]').exists()).toBe(true)
    await inspWrapper.get('[data-testid="inspector-tab-notes"]').trigger('click')
    expect(inspWrapper.find('[data-testid="inspector-more-annotations"]').exists()).toBe(true)
    inspWrapper.unmount()

    const ovWrapper = mount(LogbookDatabaseOverview, {
      props: {
        overview: {
          servers: [],
          databases: [{
            server_id: 's1', server_name: 'SRV1', server_engine: 'mssql',
            database_id: 'db1', database_name: 'Ventas', canonical_key: 's1/Ventas',
            database_state: 'ONLINE', has_note: false, db_status: '',
            total_objects: 1, documented_objects: 0, total_routines: 0, documented_routines: 0,
            total_columns: 0, documented_columns: 0,
            draft_count: 0, validated_count: 0, coverage_pct: 0,
          }],
          active_database: null,
        } as never,
        loading: false,
        assetAppLinks: [
          { application_id: 'a1', application_name: 'App1', criticality: 'high', asset_kind: 'database', asset_key: 's1/Ventas', usage_role: 'uses' },
          { application_id: 'a2', application_name: 'App2', criticality: 'high', asset_kind: 'database', asset_key: 's1/Ventas', usage_role: 'uses' },
          { application_id: 'a3', application_name: 'App3', criticality: 'high', asset_kind: 'database', asset_key: 's1/Ventas', usage_role: 'uses' },
        ],
      },
    })
    expect(ovWrapper.get('[data-testid="overview-db-apps-overflow-db1"]').text()).toBe('+1')
    ovWrapper.unmount()
  })

  it('C5 & N15: LogbookInspectorPanel shows +N apps beyond 12 and supports keyboard ArrowDown + Enter', async () => {
    const saveAssetsSpy = vi.fn(async () => [])
    setApiOverride({
      ...createFallbackMockApi(),
      saveApplicationAssets: saveAssetsSpy,
    })
    const apps: ApplicationRecord[] = Array.from({ length: 15 }, (_, i) => ({
      id: `app-${i}`, name: `App_${i}`, slug: `app_${i}`, kind: 'application', environment: 'prod',
      criticality: 'medium', lifecycle: 'active', owner: '', repo_url: '', tags: [], notes: '',
      asset_count: 0, created_at: '', updated_at: '',
    }))
    const wrapper = mount(LogbookInspectorPanel, {
      props: {
        selected: {
          kind: 'database', canonicalKey: 's1/Ventas', label: 'Ventas',
          serverId: 's1', serverName: 'SRV1', databaseId: 'db1', databaseName: 'Ventas',
          objectId: '', schemaName: '', objectName: '', columnName: '',
        },
        descDraft: '',
        savingDesc: false,
        savingDep: false,
        descSavedAt: null,
        columnsByObj: {},
        annotations: [],
        bookmarks: [],
        dependencies: [],
        servers: [makeServer()],
        databasesByServer: { s1: [makeDb()] },
        savedQueries: [],
        applications: apps,
        assetAppLinks: [],
      },
    })
    const input = wrapper.get('[data-testid="logbook-link-app-input"]')
    await input.trigger('focus')
    expect(wrapper.find('[data-testid="logbook-link-app-more"]').exists()).toBe(true)
    await input.trigger('keydown', { key: 'ArrowDown' })
    await input.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(saveAssetsSpy).toHaveBeenCalledWith(expect.objectContaining({ application_id: 'app-0' }))
    wrapper.unmount()
  })

  it('C6: ExplorerView keeps DatabaseMatcherPanel pasted text after opening a matched object', async () => {
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer()]),
      matchDatabasesByIdentifiers: vi.fn(async () => ({
        terms: ['dbo.Orders'],
        candidates: [{
          server_id: 's1', server_name: 'SRV1', engine: 'mssql', database_id: 'db1', database_name: 'Ventas',
          score: 10, matched_terms_count: 1, total_terms_count: 1, exact_match_count: 1, coverage_pct: 100,
          missing_terms: [],
          matches: [{ term: 'dbo.Orders', kind: 'table', match_type: 'exact', object_id: 'o1', schema_name: 'dbo', object_name: 'Orders', column_name: '', data_type: '' }],
          last_write_at: '', last_read_at: '', ddl_modified_at: '',
        }],
      })),
      getObjectDetail: vi.fn(async () => ({
        object: {
          id: 'o1', database_id: 'db1', schema_name: 'dbo', name: 'Orders',
          object_type: 'table', row_estimate: 10, description: '', metadata_json: '', parent_object_id: '',
          is_encrypted: false, content_hash: '', last_seen_at: '',
        },
        database: makeDb(),
        server: makeServer(),
        columns: [], foreign_keys: [], annotations: [],
      })),
    })
    const wrapper = mount(ExplorerView)
    await flushPromises()
    await wrapper.get('[data-testid="explorer-mode-matcher"]').trigger('click')
    const textarea = wrapper.get('[data-testid="db-matcher-input"]')
    await textarea.setValue('SELECT * FROM dbo.Orders')
    await wrapper.get('[data-testid="db-matcher-run-btn"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="db-matcher-candidate-db1"] button').trigger('click')
    await flushPromises()
    // Switch back to matcher mode -> pasted text must still be there!
    await wrapper.get('[data-testid="explorer-mode-matcher"]').trigger('click')
    expect((wrapper.get('[data-testid="db-matcher-input"]').element as HTMLTextAreaElement).value).toBe('SELECT * FROM dbo.Orders')
    wrapper.unmount()
  })

  it('C7: ApplicationsView confirms asset removal, disables +Contexto IA for account-only apps, distinguishes filtered empty state, and keeps Coverage unfiltered', async () => {
    const deleteAssetSpy = vi.fn(async () => undefined)
    const app1: ApplicationRecord = {
      id: 'app-1', name: 'OnlyAccountsApp', slug: 'only-accounts', kind: 'application', environment: 'prod',
      criticality: 'high', lifecycle: 'active', owner: '', repo_url: '', tags: [], notes: '',
      asset_count: 1, created_at: '', updated_at: '',
    }
    setApiOverride({
      ...createFallbackMockApi(),
      listApplications: vi.fn(async (filter?: { search?: string; kind?: string }) =>
        filter?.search || filter?.kind ? [] : [app1]
      ),
      getApplicationDetail: vi.fn(async () => ({
        application: app1,
        assets: [{
          id: 'asset-p1', application_id: 'app-1', asset_kind: 'principal', asset_key: 's1/svc_app',
          display_name: 'svc_app', usage_role: 'auth', notes: 'service login', created_at: '', updated_at: '',
          resolved: true, server_id: 's1', server_name: 'SRV1', engine: 'mssql', database_id: '', database_name: '',
          object_id: '', routine_id: '', shared_with_apps: [],
        }],
        summary: {
          total_assets: 1, server_count: 0, database_count: 0, object_count: 0, routine_count: 0,
          principal_count: 1, external_count: 0, shared_asset_count: 0, unresolved_count: 0,
        },
      })),
      deleteApplicationAsset: deleteAssetSpy,
      getApplicationCoverageMatrix: vi.fn(async () => ({
        total_applications: 1, total_mapped_assets: 1, shared_assets_count: 0, total_user_databases: 1, mapped_user_databases: 0,
        shared_assets: [],
        unmapped_databases: [{ server_id: 's1', server_name: 'SRV1', engine: 'mssql', database_id: 'db1', database_name: 'Ventas', asset_key: 's1/Ventas' }],
      }) as never),
    })

    const wrapper = mount(ApplicationsView)
    await flushPromises()
    // Account-only app -> +Contexto IA must be disabled with explanatory title
    const sendBtn = wrapper.get('[data-testid="app-send-context-btn"]')
    expect((sendBtn.element as HTMLButtonElement).disabled).toBe(true)
    expect(sendBtn.attributes('title')).toBeTruthy()

    // Removing asset requires confirmation
    await wrapper.get('[data-testid="app-remove-asset-asset-p1"]').trigger('click')
    expect(deleteAssetSpy).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="confirm-remove-asset-btn"]').trigger('click')
    await flushPromises()
    expect(deleteAssetSpy).toHaveBeenCalledWith('asset-p1')

    // Filtering to 0 results shows filtered empty state + keeps Coverage app picker populated
    const searchInput = wrapper.get('[data-testid="apps-search-input"]')
    await searchInput.setValue('nonexistent-xyz')
    await searchInput.trigger('keyup.enter')
    await flushPromises()
    expect(wrapper.find('[data-testid="apps-clear-filters-btn"]').exists()).toBe(true)

    await wrapper.get('[data-testid="apps-mode-coverage"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('OnlyAccountsApp')
    wrapper.unmount()
  })

  it('C8: useContextPreview omits Markdown diff in JSON/Mermaid and applyPreset clears attachedDiffContext for non-markdown formats', async () => {
    const basket = useContextBasketStore()
    const { t } = useI18n()
    const err = { value: null as string | null }
    const notice = { value: null as string | null }
    const ctx = useContextPreview(t, err as never, notice as never)

    basket.setAttachedDiffContext('Diff DESA vs PROD', '## Diff Markdown\n- removed col')
    expect(basket.format).toBe('markdown')
    ctx.preview.value = { content: '{"tables":[]}', char_count: 13, estimated_tokens: 4, privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: true } }

    // Markdown includes diff and warns that HOST_XX/IP_XX/LOGIN_XX aliases are scoped per section (F13)
    expect(ctx.formattedPreviewContent.value).toContain('## Diff Markdown')
    expect(ctx.formattedPreviewContent.value).toContain('HOST_XX')
    expect(ctx.formattedPreviewContent.value).toContain('independiente')

    // JSON omits Markdown diff so JSON stays valid
    basket.format = 'json'
    expect(() => JSON.parse(ctx.formattedPreviewContent.value)).not.toThrow()
    expect(ctx.formattedPreviewContent.value).not.toContain('## Diff Markdown')

    // Applying a mermaid preset clears attachedDiffContext
    basket.applyPreset({
      id: 'pr-1', name: 'Mermaid Preset', description: '', format: 'mermaid',
      redact_hosts: true, selection_json: '{}', created_at: '', updated_at: '',
    })
    expect(basket.format).toBe('mermaid')
    expect(basket.attachedDiffContext).toBeNull()
  })

  it('C9, C10 & N16: updated Context Builder copy, short Explorer placeholder, and all 8 new topics in HelpView (ES & EN)', () => {
    // C9: no stale "paso 1" / "paso 4" / "Contexto Inteligente"
    expect(es['context.summaryEmpty']).not.toContain('paso 1')
    expect(es['context.emptyGuideStep1']).not.toContain('Contexto Inteligente')
    expect(es['context.emptyGuideStep3']).not.toContain('paso 4')
    expect(es['context.basketEmpty']).not.toContain('paso 1')
    expect(en['context.summaryEmpty']).not.toContain('step 1')
    expect(en['context.emptyGuideStep3']).not.toContain('step 4')
    expect(es['helpCenter.tocModules']).toContain('12')
    expect(en['helpCenter.tocModules']).toContain('12')
    expect(es['helpCenter.proc.7.s3']).toContain('Actividad')
    expect(en['helpCenter.proc.7.s3']).toContain('Activity')

    // C10: concise Explorer search placeholder that does not truncate at 1280px
    expect(es['explorer.searchPlaceholder'].length).toBeLessThanOrEqual(32)
    expect(en['explorer.searchPlaceholder'].length).toBeLessThanOrEqual(32)

    // N16: all 8 newly documented topics appear in HelpView (ES and EN)
    const { setLocale } = useI18n()
    setLocale('es')
    const helpEsWrap = mount(HelpView)
    const esText = helpEsWrap.text()
    expect(esText).toContain('escaneo completo')
    expect(esText).toContain('Vista rápida')
    expect(esText).toContain('Exportar PNG y SVG')
    expect(esText).toContain('Grupos de favoritos')
    expect(esText).toContain('Permisos agrupados')
    expect(esText).toContain('Aplicaciones vinculadas desde la Bitácora')
    expect(esText).toContain('Conversión de etiquetas')
    expect(esText).toContain('«Cuentas», «Roles» y «Por objeto»')
    helpEsWrap.unmount()

    setLocale('en')
    const helpEnWrap = mount(HelpView)
    const enText = helpEnWrap.text()
    expect(enText).toContain('full scan')
    expect(enText).toContain('Quick peek')
    expect(enText).toContain('Export PNG & SVG')
    expect(enText).toContain('Bookmark groups')
    expect(enText).toContain('Grouped permissions')
    expect(enText).toContain('Applications linked from Logbook')
    expect(enText).toContain('Label conversion')
    expect(enText).toContain('"Accounts", "Roles", and "By object"')
    helpEnWrap.unmount()
  })
})
