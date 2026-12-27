import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h, KeepAlive, nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AmberOverrideModal from './components/AmberOverrideModal.vue'
import AuditResultPanel from './components/AuditResultPanel.vue'
import BaselineDiffReport from './components/BaselineDiffReport.vue'
import ExplorerBookmarksPanel from './components/ExplorerBookmarksPanel.vue'
import ExplorerQuickCatalogCard from './components/ExplorerQuickCatalogCard.vue'
import MapCascadeView from './components/MapCascadeView.vue'
import RoutineSourceCard from './components/RoutineSourceCard.vue'
import { resetI18nForTests, setLocale, t } from './i18n'
import { useAppStore } from './stores/app'
import { resetApiOverride, setApiOverride } from './types/api'
import { createFallbackMockApi } from './types/mockApi'
import type {
  AuditReport,
  CatalogBookmarkRecord,
  DBObjectRecord,
  DiffReport,
  ServerView,
} from './types/models'
import HistoryView from './views/HistoryView.vue'
import MapView from './views/MapView.vue'
import ReportsView from './views/ReportsView.vue'

function makeBm(over: Partial<CatalogBookmarkRecord>): CatalogBookmarkRecord {
  return {
    id: over.id ?? `bm-${over.target_id}`,
    target_kind: over.target_kind ?? 'database',
    target_id: over.target_id ?? 'db-1',
    server_id: over.server_id ?? 'srv-1',
    database_id: over.database_id ?? '',
    label: over.label ?? 'Item',
    group_name: over.group_name ?? '',
    tags: over.tags ?? [],
    is_favorite: over.is_favorite ?? false,
    recommended_account: over.recommended_account ?? '',
    notes: over.notes ?? '',
    created_at: '',
    updated_at: '',
    ...over,
  }
}

describe('PR 7 (G33-G36) UI fixes', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetI18nForTests()
    setLocale('es')
  })

  afterEach(() => {
    vi.useRealTimers()
    resetApiOverride()
    resetI18nForTests()
    vi.restoreAllMocks()
  })

  it('G33: surfaces Windows network errors containing "abort" while treating real cancels silently', async () => {
    const winErr = 'read tcp: wsarecv: An established connection was aborted by the software in your host machine'
    const dlMock = vi.fn().mockRejectedValueOnce(new Error(winErr))
    setApiOverride({
      ...createFallbackMockApi(),
      downloadAndInstallUpdate: dlMock,
      cancelUpdateDownload: vi.fn().mockResolvedValue(undefined),
    })

    const store = useAppStore()
    await expect(store.downloadAndInstallUpdate()).rejects.toThrow(winErr)
    expect(store.updateError).toContain('aborted')

    dlMock.mockRejectedValueOnce(new Error('context canceled'))
    const cancelRes = await store.downloadAndInstallUpdate()
    expect(cancelRes.launched).toBe(false)
    expect(store.updateError).toBeNull()

    dlMock.mockImplementationOnce(async () => {
      await store.cancelUpdateDownload()
      throw new Error('network failed during shutdown')
    })
    const manualCancelRes = await store.downloadAndInstallUpdate()
    expect(manualCancelRes.launched).toBe(false)
    expect(store.updateError).toBeNull()
  })

  it('G34: groups all >50 bookmarks before slicing rows so folders keep exact counts and sizes', async () => {
    const bookmarks: CatalogBookmarkRecord[] = []
    for (let i = 0; i < 35; i++) {
      bookmarks.push(
        makeBm({ target_id: `a-${i}`, server_id: 'srv-a', database_id: `a-${i}`, label: `Alpha_${i}`, group_name: 'Alpha', size_mb: 10 })
      )
    }
    for (let i = 0; i < 20; i++) {
      bookmarks.push(
        makeBm({ target_id: `b-${i}`, server_id: 'srv-b', database_id: `b-${i}`, label: `Beta_${i}`, group_name: 'Beta', size_mb: 20 })
      )
    }
    for (let i = 0; i < 10; i++) {
      bookmarks.push(
        makeBm({ target_id: `g-${i}`, server_id: 'srv-g', database_id: `g-${i}`, label: `Gamma_${i}`, group_name: 'Gamma', size_mb: 30 })
      )
    }

    const wrapper = mount(ExplorerBookmarksPanel, { props: { bookmarks } })

    expect(wrapper.find('[data-testid="bookmark-group-alpha"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="bookmark-group-beta"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="bookmark-group-gamma"]').exists()).toBe(true)

    expect(wrapper.get('[data-testid="bookmark-group-size-alpha"]').text()).toBe('350.0 MB')
    expect(wrapper.get('[data-testid="bookmark-group-size-beta"]').text()).toBe('400.0 MB')
    expect(wrapper.get('[data-testid="bookmark-group-size-gamma"]').text()).toBe('300.0 MB')
    expect(wrapper.get('[data-testid="bookmark-group-toggle-alpha"]').text()).toContain('35')
    expect(wrapper.get('[data-testid="bookmark-group-toggle-beta"]').text()).toContain('20')
    expect(wrapper.get('[data-testid="bookmark-group-toggle-gamma"]').text()).toContain('10')

    expect(wrapper.findAll('[data-testid^="bookmark-hit-"]').length).toBe(50)

    await wrapper.get('[data-testid="bookmarks-more"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="bookmark-hit-"]').length).toBe(65)
  })

  it('G35: ExplorerQuickCatalogCard avoids JSON.parse during sort and filter across 10,000 tables', async () => {
    const objects: DBObjectRecord[] = new Array(10_000)
    for (let i = 0; i < 10_000; i++) {
      objects[i] = {
        id: `obj-${i}`,
        database_id: 'db-1',
        parent_object_id: '',
        schema_name: 'dbo',
        name: i === 9999 ? 'ZebraBigTable' : `Table_${i}`,
        object_type: 'table',
        row_estimate: i,
        description: i === 9999 ? 'largest' : '',
        is_encrypted: false,
        content_hash: '',
        last_seen_at: '',
        metadata_json: JSON.stringify({
          storage: { total_mb: i * 0.5, data_mb: i * 0.4, index_mb: i * 0.1 },
        }),
      }
    }

    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn().mockResolvedValue([{ id: 'srv-1', name: 'SQL1', engine: 'mssql', host: '10.0.0.1' }]),
      listServerDatabases: vi.fn().mockResolvedValue([{ id: 'db-1', server_id: 'srv-1', name: 'ERP', state: 'ONLINE', accessible: true, size_mb: 5000 }]),
      listServerDatabaseActivity: vi.fn().mockResolvedValue({}),
      listDatabaseCatalog: vi.fn().mockResolvedValue({ database: { id: 'db-1', name: 'ERP' }, objects, routines: [], foreign_keys: [] }),
    })

    const wrapper = mount(ExplorerQuickCatalogCard)
    await flushPromises()

    const parseSpy = vi.spyOn(JSON, 'parse')
    const start = performance.now()
    await wrapper.get('[data-testid="quick-catalog-sort-select"]').setValue('size_desc')
    await wrapper.get('[data-testid="quick-catalog-filter-input"]').setValue('ZebraBig')
    await nextTick()
    const elapsed = performance.now() - start

    expect(parseSpy).toHaveBeenCalledTimes(0)
    expect(elapsed).toBeLessThan(500)
    expect(wrapper.find('[data-testid="quick-catalog-obj-obj-9999"]').exists()).toBe(true)
  })

  it('G35: ReportsView skips redundant preview on csv_target/format change and redundant meta reload on reactivate', async () => {
    vi.useFakeTimers()
    const metaSpy = vi.fn().mockResolvedValue({
      servers: [{ id: 'srv-1', name: 'SQL1', engine: 'mssql', database_count: 1, total_size_mb: 100 }],
      databases: [{ id: 'db-1', server_id: 'srv-1', server_name: 'SQL1', engine: 'mssql', name: 'ERP', size_mb: 100, is_system: false, not_visible: false }],
      applications: [],
      bookmark_groups: [],
      operational_statuses: [],
      enforce_host_redaction: false,
    })
    const previewSpy = vi.fn().mockResolvedValue({
      scope_label: 'Todo',
      preview_limit: 100,
      summary: {
        servers_count: 1, databases_count: 1, tables_count: 1, total_size_mb: 100, data_mb: 80, index_mb: 10, log_mb: 10, free_mb: 0,
        identified_db_count: 0, identified_size_mb: 0, unmapped_db_count: 1, unmapped_size_mb: 100,
        cleanup_candidate_count: 0, cleanup_candidate_mb: 0, reclaimable_free_and_log_mb: 0, blocker_count: 0,
        redacted: false, policy_forced_redaction: false, generated_at: '2026-12-26T00:00:00Z',
      },
      data: {
        databases: [], top_tables: [], blockers: [], dependencies: [], accounts: [], cleanup: [],
        total_databases: 0, total_top_tables: 0, total_blockers: 0, total_dependencies: 0, total_accounts: 0, total_cleanup: 0,
      },
    })
    setApiOverride({
      ...createFallbackMockApi(),
      getReportCatalogMeta: metaSpy,
      previewCustomReport: previewSpy,
      listReportPresets: vi.fn().mockResolvedValue([]),
    })

    const showReports = ref(true)
    const Host = defineComponent({
      setup() {
        return () => h(KeepAlive, null, () => (showReports.value ? h(ReportsView) : h('div')))
      },
    })
    const wrapper = mount(Host)
    await flushPromises()
    expect(metaSpy).toHaveBeenCalledTimes(1)
    expect(previewSpy).toHaveBeenCalledTimes(1)

    // Changing csv_target only must not trigger previewCustomReport.
    await wrapper.get('[data-testid="report-csv-target"]').setValue('top_tables')
    vi.advanceTimersByTime(300)
    await flushPromises()
    expect(previewSpy).toHaveBeenCalledTimes(1)

    // Deactivating and reactivating without catalog changes must not reload meta.
    showReports.value = false
    await nextTick()
    showReports.value = true
    await flushPromises()
    expect(metaSpy).toHaveBeenCalledTimes(1)
  })

  it('G36: all 6 clipboard copy sites report common.clipboardCopyFailed when writeText rejects', async () => {
    const failedMsg = t('common.clipboardCopyFailed')
    const writeText = vi.fn().mockRejectedValue(new Error('denied'))
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    // 1. AmberOverrideModal
    const amberSrv: ServerView = {
      id: 'srv-1', name: 'SQL1', engine: 'mssql', engine_version: '16.0', engine_major_version: 16, engine_edition: 'Standard',
      host: '10.0.0.1', port: 1433, instance_name: '', default_db: 'master', auth_mode: 'sql', username: 'ro',
      tls_mode: 'disable', trust_server_cert: false, save_password: false, has_saved_password: true,
      ro_override_allowed: false, last_audit_status: 'amber', last_audit_json: '', last_scanned_at: '',
      database_count: 1, scanning: false,
    }
    const amberReport: AuditReport = {
      status: 'amber',
      engine_version: '16.0',
      engine_major_version: 16,
      engine_edition: 'Standard',
      recommended_ro_script: 'GRANT VIEW DEFINITION TO ro;',
      issues: [{ severity: 'amber', code: 'x', message: 'warn', detail: '' }],
      warnings: [],
    }
    const wAmber = mount(AmberOverrideModal, {
      props: { open: true, server: amberSrv, report: amberReport, loading: false, scriptText: amberReport.recommended_ro_script },
    })
    await wAmber.get('[data-testid="amber-copy-ro-script-btn"]').trigger('click')
    await flushPromises()
    expect(wAmber.get('[data-testid="amber-copy-error"]').text()).toContain(failedMsg)

    // 2. AuditResultPanel
    const wAudit = mount(AuditResultPanel, {
      props: { serverId: 'srv-1', status: 'green', report: amberReport, scriptText: 'SELECT 1;', roOverrideAllowed: false },
    })
    await wAudit.get('[data-testid="copy-script-srv-1"]').trigger('click')
    await flushPromises()
    expect(wAudit.get('[data-testid="audit-copy-error"]').text()).toContain(failedMsg)

    // 3. BaselineDiffReport
    const diffReport: DiffReport = {
      left: { kind: 'baseline', id: 'b1', label: 'L', server_name: 'SQL1', database_name: 'DB', engine: 'mssql', captured_at: '', schema_hash: 'h1' },
      right: { kind: 'baseline', id: 'b2', label: 'R', server_name: 'SQL1', database_name: 'DB', engine: 'mssql', captured_at: '', schema_hash: 'h2' },
      options: { ignore_schema: false, ignore_whitespace: true, ignore_comments: true, normalize_self_db_name: false, include_permissions: false },
      generated_at: '2026-12-26T00:00:00Z',
      summary: {
        total_changes: 1, breaking_count: 1, warning_count: 0, info_count: 0,
        objects_added: 0, objects_removed: 0, objects_modified: 0, objects_unchanged: 0,
        columns_added: 0, columns_removed: 0, columns_modified: 0,
        foreign_keys_added: 0, foreign_keys_removed: 0,
        routines_added: 0, routines_removed: 0, routines_modified: 1, routines_unchanged: 0,
        permissions_added: 0, permissions_removed: 0, permissions_modified: 0,
        memberships_added: 0, memberships_removed: 0,
        same_schema_hash: false, cross_database: false, cross_engine: false,
      },
      objects: [],
      routines: [{
        key: 'dbo.sp_a',
        schema_name: 'dbo',
        name: 'sp_a',
        routine_type: 'procedure',
        change: 'modified',
        severity: 'breaking',
        reasons: ['definition_changed'],
        hunks: [{ kind: 'add', old_line: 0, new_line: 1, text: 'SELECT 1' }],
        added_lines: 1,
        removed_lines: 0,
      }],
      foreign_keys: [],
      permissions: [],
      role_memberships: [],
      notes: [],
    }
    const wDiff = mount(BaselineDiffReport, { props: { report: diffReport } })
    await wDiff.findAll('button').find((b) => b.text().includes(t('history.diffCopyHunkBtn')))!.trigger('click')
    await flushPromises()
    expect(wDiff.get('[data-testid="diff-copy-error"]').text()).toContain(failedMsg)

    // 4. RoutineSourceCard
    setApiOverride({
      ...createFallbackMockApi(),
      queryTargetAccess: vi.fn().mockResolvedValue({ entries: [], total: 0 }),
    })
    const wRt = mount(RoutineSourceCard, {
      props: {
        routine: {
          id: 'rt-1', database_id: 'db-1', schema_name: 'dbo', name: 'sp_a', routine_type: 'procedure',
          signature: '', description: '', definition: 'SELECT 1', is_encrypted: false, content_hash: '', last_seen_at: '',
        },
        serverId: 'srv-1',
        databaseName: 'DB',
      },
    })
    await wRt.get('[data-testid="routine-copy-sql-btn"]').trigger('click')
    await flushPromises()
    expect(wRt.get('[data-testid="routine-copy-error"]').text()).toContain(failedMsg)

    // 5. MapView
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn().mockResolvedValue([]),
    })
    const wMap = mount(MapView)
    await flushPromises()
    const vm = wMap.vm as unknown as { copyToClipboard: (text: string) => Promise<void> }
    await vm.copyToClipboard('SQL-PROD-01')
    await flushPromises()
    expect(wMap.text()).toContain(failedMsg)

    // 6. MapCascadeView
    const wCascade = mount(MapCascadeView, { props: { initialIntent: null } })
    await flushPromises()
    const cascadeVm = wCascade.vm as unknown as { copyNodeLabel: (text: string) => Promise<void> }
    await cascadeVm.copyNodeLabel('dbo.Orders')
    await flushPromises()
    expect(wCascade.text()).toContain(failedMsg)
  })

  it('G36: HistoryView discards stale loadBaselines responses and surfaces listServers errors', async () => {
    let resolveSlow!: (v: unknown) => void
    const slowPromise = new Promise((r) => { resolveSlow = r })
    const listBaselines = vi.fn()
      .mockReturnValueOnce(slowPromise)
      .mockResolvedValueOnce([{
        id: 'b-new', server_id: 'srv-1', server_name: 'SQL1', database_id: 'db-1', database_name: 'ERP',
        engine: 'mssql', label: 'NewBaseline', category: 'manual',
        summary: { tables: 1, views: 0, routines: 0, foreign_keys: 0, permissions: 0 },
        compressed_size: 10, sha256: 'abc123', created_at: '2026-12-26T00:00:00Z', updated_at: '2026-12-26T00:00:00Z',
      }])
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn().mockRejectedValue(new Error('servers boom')),
      listDatabaseBaselines: listBaselines,
    })

    const wrapper = mount(HistoryView)
    await flushPromises()

    // Error from listServers must remain visible even after loadBaselines succeeds.
    expect(wrapper.get('[role="alert"]').text()).toContain('servers boom')

    // Trigger a newer loadBaselines before the slow first response resolves.
    await wrapper.get('[data-testid="history-search-input"]').setValue('New')
    await flushPromises()
    expect(wrapper.text()).toContain('NewBaseline')

    resolveSlow([{
      id: 'b-stale', server_id: 'srv-1', server_name: 'SQL1', database_id: 'db-1', database_name: 'ERP',
      engine: 'mssql', label: 'StaleBaseline', category: 'manual',
      summary: { tables: 1, views: 0, routines: 0, foreign_keys: 0, permissions: 0 },
      compressed_size: 10, sha256: 'old123', created_at: '2026-12-25T00:00:00Z', updated_at: '2026-12-25T00:00:00Z',
    }])
    await flushPromises()

    expect(wrapper.text()).toContain('NewBaseline')
    expect(wrapper.text()).not.toContain('StaleBaseline')
  })

  it('G36: MapCascadeView shows real search totals and expands past 12 results', async () => {
    const objs = Array.from({ length: 25 }, (_, i) => ({
      id: `o-${i}`, database_id: 'db-1', database_name: 'ERP', schema_name: 'dbo', name: `Tbl_${i}`, object_type: 'table',
    }))
    const rts = Array.from({ length: 18 }, (_, i) => ({
      id: `r-${i}`, database_id: 'db-1', database_name: 'ERP', schema_name: 'dbo', name: `sp_${i}`, routine_type: 'procedure',
    }))
    setApiOverride({
      ...createFallbackMockApi(),
      searchCatalog: vi.fn().mockResolvedValue({ objects: objs, routines: rts }),
    })

    const wrapper = mount(MapCascadeView, { props: { initialIntent: null } })
    await wrapper.get('[data-testid="map-cascade-search-input"]').setValue('Tbl')
    await wrapper.get('[data-testid="map-cascade-search-btn"]').trigger('click')
    await flushPromises()

    const dd = wrapper.get('[data-testid="map-cascade-search-dropdown"]')
    expect(dd.text()).toContain('25')
    expect(dd.text()).toContain('18')
    expect(wrapper.findAll('[data-testid^="cascade-pick-obj-"]').length).toBe(12)
    expect(wrapper.findAll('[data-testid^="cascade-pick-rt-"]').length).toBe(12)

    await wrapper.get('[data-testid="cascade-search-objects-more"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="cascade-pick-obj-"]').length).toBe(24)

    await wrapper.get('[data-testid="cascade-search-routines-more"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="cascade-pick-rt-"]').length).toBe(18)
  })
})
