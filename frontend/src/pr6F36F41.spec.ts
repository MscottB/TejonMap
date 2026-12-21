import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, KeepAlive, nextTick, ref } from 'vue'
import ContextCatalogBrowser from './components/ContextCatalogBrowser.vue'
import ContextRelationsDrawer from './components/ContextRelationsDrawer.vue'
import MapQuickPeekModal from './components/MapQuickPeekModal.vue'
import PermissionLensPanel from './components/PermissionLensPanel.vue'
import SmartContextPanel from './components/SmartContextPanel.vue'
import { useContextPreview } from './composables/useContextPreview'
import { useI18n } from './i18n'
import { useAppStore } from './stores/app'
import { useContextBasketStore } from './stores/contextBasket'
import { resetApiOverride, setApiOverride } from './types/api'
import type { CatalogBookmarkRecord, DatabaseRecord, ServerView, UpdateActionResult } from './types/api'
import { createFallbackMockApi } from './types/mockApi'
import AccessGovernanceView from './views/AccessGovernanceView.vue'
import ExplorerView from './views/ExplorerView.vue'

function makeServer(id: string, name: string): ServerView {
  return {
    id,
    name,
    engine: 'mssql',
    host: '10.0.0.1',
    port: 1433,
    instance_name: '',
    default_db: 'master',
    auth_mode: 'sql',
    username: 'ro',
    tls_mode: 'true',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    last_audit_status: 'green',
    ro_override_allowed: false,
    ro_override_reason: '',
    ro_override_actor: '',
    engine_version: '',
    engine_major_version: 0,
    engine_edition: '',
    last_audit_json: '',
    last_scanned_at: '',
    database_count: 1,
    scanning: false,
  }
}

function makeDB(id: string, serverId: string, name: string): DatabaseRecord {
  return {
    id,
    server_id: serverId,
    name,
    state: 'ONLINE',
    accessible: true,
    owner: 'dbo',
    collation: '',
    size_mb: 1,
    metadata_json: '',
    last_seen_at: '',
  }
}

function makeDeprecatedBookmark(dbId: string): CatalogBookmarkRecord {
  return {
    id: `bm-${dbId}`,
    target_kind: 'database',
    target_id: dbId,
    server_id: 's1',
    database_id: dbId,
    label: 'LegacyDB',
    tags: ['db_status:deprecated'],
    is_favorite: false,
    group_name: '',
    recommended_account: '',
    notes: '',
    created_at: '2026-12-21T00:00:00Z',
    updated_at: '2026-12-21T00:00:00Z',
  }
}

describe('PR 6 UI Fixes (F36-F41)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    const { setLocale } = useI18n()
    setLocale('es')
    resetApiOverride()
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('F36: ContextCatalogBrowser and SmartContextPanel translate deprecated DB status in ES and EN', async () => {
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer('s1', 'SQL1')]),
      listServerDatabases: vi.fn(async () => [makeDB('d1', 's1', 'LegacyDB')]),
      listCatalogBookmarks: vi.fn(async () => [makeDeprecatedBookmark('d1')]),
      listSavedQueries: vi.fn(async () => []),
      listApplications: vi.fn(async () => []),
      listDatabaseCatalog: vi.fn(async () => ({ database: makeDB('d1', 's1', 'LegacyDB'), objects: [], routines: [] })),
    })

    const catEs = mount(ContextCatalogBrowser)
    const smartEs = mount(SmartContextPanel)
    await flushPromises()
    expect(catEs.text()).toContain('Obsoleta')
    expect(catEs.text()).not.toContain('dbStatus.deprecated')
    expect(smartEs.text()).toContain('Obsoleta')
    expect(smartEs.text()).not.toContain('dbStatus.deprecated')

    const { setLocale } = useI18n()
    setLocale('en')
    await nextTick()
    expect(catEs.text()).toContain('Deprecated')
    expect(catEs.text()).not.toContain('dbStatus.deprecated')
    expect(smartEs.text()).toContain('Deprecated')
    expect(smartEs.text()).not.toContain('dbStatus.deprecated')
  })

  it('F37: handleCopyPart refreshes stale preview, copies fresh part, warns on total change, and fails if part vanished', async () => {
    const clipboardSpy = vi.fn(async (_text: string) => {})
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: clipboardSpy },
      configurable: true,
    })
    const { t } = useI18n()
    const basket = useContextBasketStore()
    basket.tokenBudgetLimit = 100 // 400 chars max per part
    basket.addObject('o1', 'dbo.A')

    const makeBody = (tag: string, lines: number) =>
      Array.from({ length: lines }, (_, i) => `## Sec ${tag}_${i}\n${'x'.repeat(120)}`).join('\n\n')

    let version = 1
    setApiOverride({
      ...createFallbackMockApi(),
      previewAIContext: vi.fn(async () => {
        const content = version === 1 ? makeBody('V1', 5) : version === 2 ? makeBody('V2', 7) : '## OnlyOne\nshort'
        return {
          content,
          char_count: content.length,
          estimated_tokens: 100,
          privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: false },
        }
      }),
    })

    const errorRef = ref<string | null>(null)
    const noticeRef = ref<string | null>(null)
    const preview = useContextPreview(t, errorRef, noticeRef, { debounceMs: 500 })
    await preview.refreshPreview()
    const oldPart2 = preview.contextParts.value[1]!
    expect(oldPart2).toBeDefined()
    expect(oldPart2.content).toContain('V1_')

    // Mutate basket without waiting for debounce: V2 has more parts.
    version = 2
    basket.addObject('o2', 'dbo.B')
    const ok2 = await preview.handleCopyPart(oldPart2)
    expect(ok2).toBe(true)
    expect(clipboardSpy).toHaveBeenCalledTimes(1)
    expect(clipboardSpy.mock.calls[0]![0]).toContain('V2_')
    expect(clipboardSpy.mock.calls[0]![0]).not.toContain('V1_')
    expect(noticeRef.value ?? '').toContain(String(oldPart2.total))

    // Mutate basket so only 1 part remains; requesting stale Part 2 must fail without copying.
    clipboardSpy.mockClear()
    errorRef.value = null
    const staleTotal = preview.contextParts.value.length
    version = 3
    basket.addObject('o3', 'dbo.C')
    const okMissing = await preview.handleCopyPart({
      index: 2,
      total: staleTotal,
      content: 'stale',
      chars: 5,
      tokens: 2,
    })
    expect(okMissing).toBe(false)
    expect(clipboardSpy).not.toHaveBeenCalled()
    expect(errorRef.value).toBeTruthy()
  })

  it('F38: ContextCatalogBrowser and SmartContextPanel reload on KeepAlive reactivation and applicationsVersion bump', async () => {
    const listServersSpy = vi.fn(async () => [makeServer('s1', 'SQL1')])
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: listServersSpy,
      listServerDatabases: vi.fn(async () => [makeDB('d1', 's1', 'ERP')]),
      listCatalogBookmarks: vi.fn(async () => []),
      listSavedQueries: vi.fn(async () => []),
      listApplications: vi.fn(async () => []),
      listDatabaseCatalog: vi.fn(async () => ({ database: makeDB('d1', 's1', 'LegacyDB'), objects: [], routines: [] })),
    })

    const appStore = useAppStore()
    const Host = defineComponent({
      components: { KeepAlive, ContextCatalogBrowser, SmartContextPanel },
      setup() {
        const show = ref(true)
        return { show }
      },
      template: `<KeepAlive><div v-if="show"><ContextCatalogBrowser /><SmartContextPanel /></div></KeepAlive>`,
    })
    const wrapper = mount(Host)
    await flushPromises()
    // Exactly 1 initial call per component (no double load on mount).
    expect(listServersSpy).toHaveBeenCalledTimes(2)

    // Deactivate + reactivate -> reloads both.
    wrapper.vm.show = false
    await nextTick()
    wrapper.vm.show = true
    await flushPromises()
    expect(listServersSpy).toHaveBeenCalledTimes(4)

    // Bumping applicationsVersion -> reloads both.
    appStore.bumpApplicationsVersion()
    await flushPromises()
    expect(listServersSpy).toHaveBeenCalledTimes(6)
    wrapper.unmount()
  })

  it('F39: surfaces load/clipboard errors and suppresses red error when update download is cancelled', async () => {
    // PermissionLensPanel loadServers failure
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => {
        throw new Error('lens servers boom')
      }),
      listPrincipals: vi.fn(async () => []),
    })
    const lens = mount(PermissionLensPanel)
    await flushPromises()
    expect(lens.find('[data-testid="permission-lens-error"]').text()).toContain('lens servers boom')

    // SmartContextPanel loadDatabaseOptions failure + retry button
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => {
        throw new Error('smart db boom')
      }),
    })
    const smart = mount(SmartContextPanel)
    await flushPromises()
    expect(smart.find('[data-testid="smart-context-db-error"]').text()).toContain('smart db boom')

    // ExplorerView loadBookmarks failure + retry button
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => []),
      listCatalogBookmarks: vi.fn(async () => {
        throw new Error('bookmarks boom')
      }),
      listAllApplicationAssetLinks: vi.fn(async () => []),
    })
    const explorer = mount(ExplorerView)
    await flushPromises()
    expect(explorer.find('[data-testid="explorer-bookmarks-error"]').text()).toContain('bookmarks boom')

    // Clipboard failure in MapQuickPeekModal (keeps columns visible)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn(async () => { throw new Error('denied') }) },
      configurable: true,
    })
    setApiOverride({
      ...createFallbackMockApi(),
      getObjectDetail: vi.fn(async () => ({
        object: {
          id: 'o1', database_id: 'd1', schema_name: 'dbo', name: 'Orders', object_type: 'table',
          parent_object_id: '', row_estimate: 5, description: '', is_encrypted: false,
          metadata_json: '', content_hash: '', last_seen_at: '',
        },
        database: makeDB('d1', 's1', 'ERP'),
        server: makeServer('s1', 'SQL1'),
        columns: [{ id: 'c1', object_id: 'o1', ordinal_pos: 1, name: 'id', data_type: 'int', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' }],
        foreign_keys: [],
        annotations: [],
      })),
    })
    const peek = mount(MapQuickPeekModal, {
      props: {
        open: true,
        target: { kind: 'object', id: 'o1', label: 'dbo.Orders', serverId: 's1', databaseId: 'd1', databaseName: 'ERP' },
      },
    })
    await flushPromises()
    await peek.get('[data-testid="quick-peek-copy-btn"]').trigger('click')
    await flushPromises()
    expect(peek.find('[data-testid="quick-peek-copy-error"]').exists()).toBe(true)
    expect(peek.text()).toContain('id')

    // Clipboard failure in AccessGovernanceView
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer('s1', 'SQL1')]),
      getServerAccessGovernance: vi.fn(async () => ({
        server_id: 's1',
        server_name: 'SQL1',
        engine: 'mssql',
        visibility: {
          level: 'partial',
          can_scan_principals: true,
          can_scan_permissions: false,
          can_scan_sessions: false,
          last_scanned_at: '2026-12-21T00:00:00Z',
          limitations: [{ code: 'lim_1', severity: 'warning', scope: 'server', message: 'Missing view perm', remediation_sql: 'GRANT VIEW SERVER STATE TO ro;' }],
          warnings: [],
        },
        summary: {
          total_accounts: 0,
          system_principals: 0,
          admin_accounts: 0,
          write_accounts: 0,
          execute_accounts: 0,
          read_only_accounts: 0,
          disabled_accounts: 0,
          documented_accounts: 0,
          undocumented_accounts: 0,
        },
        databases: [],
        accounts: [],
      })),
    })
    const access = mount(AccessGovernanceView)
    await flushPromises()
    const copyBtn = access.findAll('button').find((b) => b.text().includes('SQL') || b.text().toLowerCase().includes('copiar'))
    expect(copyBtn).toBeDefined()
    await copyBtn!.trigger('click')
    await flushPromises()
    expect(access.find('[data-testid="access-report-error"]').exists()).toBe(true)

    // Cancel update download must not leave a red error
    let rejectDownload: ((e: Error) => void) | null = null
    setApiOverride({
      ...createFallbackMockApi(),
      downloadAndInstallUpdate: vi.fn(
        () => new Promise<UpdateActionResult>((_, reject) => { rejectDownload = reject })
      ),
      cancelUpdateDownload: vi.fn(async () => {
        rejectDownload?.(new Error('Descarga cancelada'))
      }),
    })
    const appStore = useAppStore()
    const dlPromise = appStore.downloadAndInstallUpdate()
    await appStore.cancelUpdateDownload()
    await dlPromise
    expect(appStore.updateError).toBeNull()
    expect(appStore.updateDownloading).toBe(false)
  })

  it('F41: ContextRelationsDrawer paginates all 4 tabs at 50 items with show-more buttons', async () => {
    const mkTables = Array.from({ length: 70 }, (_, i) => ({
      id: `t-${i}`, label: `dbo.Table_${i}`, database_id: 'd1', database_name: 'ERP',
      server_id: 's1', group: 'fk_parent', confidence: 'high', evidence: 'FK',
    }))
    const mkRoutines = Array.from({ length: 70 }, (_, i) => ({
      id: `r-${i}`, label: `dbo.sp_${i}`, routine_type: 'procedure', database_id: 'd1',
      database_name: 'ERP', reason: 'references_table', evidence: 'dbo.Main',
    }))
    const mkQueries = Array.from({ length: 70 }, (_, i) => ({
      id: `q-${i}`, title: `Query ${i}`, database_id: 'd1', database_name: 'ERP', matched_table: 'dbo.Main',
    }))
    const mkEdges = Array.from({ length: 70 }, (_, i) => ({
      key: `k-${i}`, server_id: 's1', database_id: 'd1', database_name: 'ERP',
      src_object_id: 'o0', src_object_name: 'dbo.Main', src_column: 'cid',
      dst_object_id: `t-${i}`, dst_object_name: `dbo.Table_${i}`, dst_column: 'id',
      source: 'pk_match', confidence: 'medium', evidence: 'PK', confirmed: false,
    }))

    const wrapper = mount(ContextRelationsDrawer, {
      props: {
        discovery: {
          related_tables: mkTables,
          missing_routine_tables: [],
          related_routines: mkRoutines,
          related_queries: mkQueries,
          relations: mkEdges,
          dismissed_count: 0,
        },
        loading: false,
        hasSelection: true,
      },
    })
    await wrapper.get('[data-testid="toggle-relations-panel-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="relations-more-tables"]').exists()).toBe(true)
    expect(wrapper.findAll('input[type="checkbox"]').length).toBe(50)
    await wrapper.get('[data-testid="relations-more-tables"]').trigger('click')
    expect(wrapper.findAll('input[type="checkbox"]').length).toBe(70)

    await wrapper.get('[data-testid="relations-tab-routines"]').trigger('click')
    expect(wrapper.find('[data-testid="relations-more-routines"]').exists()).toBe(true)
    expect(wrapper.findAll('input[type="checkbox"]').length).toBe(50)
    await wrapper.get('[data-testid="relations-more-routines"]').trigger('click')
    expect(wrapper.findAll('input[type="checkbox"]').length).toBe(70)

    await wrapper.get('[data-testid="relations-tab-queries"]').trigger('click')
    expect(wrapper.find('[data-testid="relations-more-queries"]').exists()).toBe(true)
    expect(wrapper.findAll('input[type="checkbox"]').length).toBe(50)
    await wrapper.get('[data-testid="relations-more-queries"]').trigger('click')
    expect(wrapper.findAll('input[type="checkbox"]').length).toBe(70)

    await wrapper.get('[data-testid="relations-tab-edges"]').trigger('click')
    expect(wrapper.find('[data-testid="relations-more-edges"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid^="confirm-virtual-rel-"]').length).toBe(50)
    await wrapper.get('[data-testid="relations-more-edges"]').trigger('click')
    expect(wrapper.findAll('[data-testid^="confirm-virtual-rel-"]').length).toBe(70)
  })
})
