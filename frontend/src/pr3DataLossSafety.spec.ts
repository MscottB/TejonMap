import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ApplicationAssetPickerModal from './components/ApplicationAssetPickerModal.vue'
import ExplorerBookmarksPanel from './components/ExplorerBookmarksPanel.vue'
import LogbookInspectorPanel from './components/LogbookInspectorPanel.vue'
import QueryRunnerModal from './components/QueryRunnerModal.vue'
import ApplicationsView from './views/ApplicationsView.vue'
import ExplorerView from './views/ExplorerView.vue'
import LogbookView from './views/LogbookView.vue'
import { resetApiOverride, setApiOverride, type ApplicationDetailView } from './types/api'
import { createFallbackMockApi } from './types/mockApi'
import { normalizeApplicationSlug } from './utils/assetAppLinks'

function deferred<T>() {
  let resolve!: (val: T) => void
  let reject!: (err: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

describe('PR 3 Data-Loss Safety (D13, D14, D15, N6/N7, N8, N10, B1, B3)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('D15: QueryRunnerModal emits modified sqlDraft when clicking Edit', async () => {
    const query = {
      id: 'q1',
      server_id: 'srv-1',
      database_id: 'db-1',
      database_name: 'ERP',
      title: 'Top orders',
      description: '',
      sql_text: 'SELECT TOP 10 * FROM dbo.Orders',
      group_name: '',
      tags: [],
      is_favorite: false,
      recommended_account: '',
      related_routine_id: '',
      created_at: '',
      updated_at: '',
    }
    const wrapper = mount(QueryRunnerModal, {
      props: { open: true, query, server: null, autoRun: false },
    })
    await flushPromises()

    const textarea = wrapper.find('textarea')
    await textarea.setValue('SELECT TOP 50 * FROM dbo.Orders WHERE Total > 100')
    const editBtn = wrapper.findAll('button').find((b) => b.text().includes('Editar') || b.text().includes('Edit'))
    expect(editBtn).toBeTruthy()
    await editBtn!.trigger('click')

    const emitted = wrapper.emitted('edit')
    expect(emitted).toBeTruthy()
    expect(emitted![0]![0]).toMatchObject({
      id: 'q1',
      sql_text: 'SELECT TOP 50 * FROM dbo.Orders WHERE Total > 100',
    })
  })

  it('N10: ExplorerBookmarksPanel confirms merge/ungroup and reports partial rename with Promise.allSettled', async () => {
    const bm1 = {
      id: 'bm-1',
      target_kind: 'database',
      target_id: 'db-1',
      server_id: 'srv-1',
      database_id: 'db-1',
      label: 'DB1',
      group_name: 'Finanzas',
      tags: [],
      is_favorite: true,
      recommended_account: '',
      notes: '',
      created_at: '',
      updated_at: '',
    }
    const bm2 = { ...bm1, id: 'bm-2', target_id: 'db-2', database_id: 'db-2', label: 'DB2' }
    const bmExisting = { ...bm1, id: 'bm-3', target_id: 'db-3', database_id: 'db-3', label: 'DB3', group_name: 'Ventas' }

    const upsertCatalogBookmark = vi
      .fn()
      .mockResolvedValueOnce({ ...bm1, group_name: 'Ventas' })
      .mockRejectedValueOnce(new Error('sqlite busy'))

    setApiOverride({ ...createFallbackMockApi(), upsertCatalogBookmark })

    const wrapper = mount(ExplorerBookmarksPanel, {
      props: { bookmarks: [bm1, bm2, bmExisting] },
    })
    await flushPromises()

    // Start renaming "Finanzas" to existing group "Ventas" -> must ask confirmation first!
    await wrapper.find('[data-testid="bookmark-group-rename-Finanzas"]').trigger('click')
    await wrapper.find('[data-testid="bookmark-group-rename-input"]').setValue('Ventas')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(wrapper.find('[data-testid="bookmark-group-rename-confirm-modal"]').exists()).toBe(true)
    expect(upsertCatalogBookmark).not.toHaveBeenCalled()

    // Confirm merge -> 1 succeeds, 1 fails -> emits succeeded item and reports partial progress.
    await wrapper.find('[data-testid="bookmark-group-rename-confirm-btn"]').trigger('click')
    await flushPromises()

    expect(upsertCatalogBookmark).toHaveBeenCalledTimes(2)
    expect(wrapper.emitted('bookmark-updated')).toHaveLength(1)
    expect(wrapper.text()).toContain('1')
    expect(wrapper.text()).toContain('2')
    expect(wrapper.text()).toContain('sqlite busy')
  })

  it('N6/N7/N8: normalizeApplicationSlug handles C#/C++/accents and LogbookInspectorPanel captures snapshot before await', async () => {
    expect(normalizeApplicationSlug('C#')).toBe('c-sharp')
    expect(normalizeApplicationSlug('C++')).toBe('c-plus-plus')
    expect(normalizeApplicationSlug('Facturación')).toBe('facturacion')
    expect(normalizeApplicationSlug('Facturacion')).toBe('facturacion')

    const linkDeferred = deferred<unknown[]>()
    const saveApplication = vi.fn()
    const saveApplicationAssets = vi.fn().mockImplementation(() => linkDeferred.promise)
    const upsertCatalogBookmark = vi.fn().mockImplementation(async (rec) => rec)
    setApiOverride({
      ...createFallbackMockApi(),
      saveApplication,
      saveApplicationAssets,
      upsertCatalogBookmark,
    })

    const nodeA = {
      kind: 'database' as const,
      canonicalKey: 'srv-1/DB_A',
      label: 'DB_A',
      subtitle: 'SQL',
      serverId: 'srv-1',
      serverName: 'SQL-1',
      databaseId: 'db-a',
      databaseName: 'DB_A',
      objectId: '',
      schemaName: '',
      objectName: '',
      columnName: '',
      routineId: '',
    }
    const nodeB = {
      ...nodeA,
      canonicalKey: 'srv-1/DB_B',
      label: 'DB_B',
      databaseId: 'db-b',
      databaseName: 'DB_B',
    }
    const bmA = {
      id: 'bm-a',
      target_kind: 'database',
      target_id: 'db-a',
      server_id: 'srv-1',
      database_id: 'db-a',
      label: 'DB_A',
      group_name: '',
      tags: ['app:Facturacion', 'finanzas'],
      is_favorite: false,
      recommended_account: '',
      notes: '',
      created_at: '',
      updated_at: '',
    }
    const bmB = { ...bmA, id: 'bm-b', target_id: 'db-b', database_id: 'db-b', label: 'DB_B', tags: ['app:OtraApp'] }

    const wrapper = mount(LogbookInspectorPanel, {
      props: {
        selected: nodeA,
        servers: [],
        databasesByServer: {},
        annotations: [],
        dependencies: [],
        bookmarks: [bmA, bmB],
        applications: [
          {
            id: 'app-fact',
            name: 'Facturación',
            slug: 'facturacion',
            kind: 'application',
            environment: '',
            criticality: 'high',
            lifecycle: 'active',
            owner: '',
            repo_url: '',
            tags: [],
            notes: '',
            asset_count: 1,
            created_at: '',
            updated_at: '',
          },
        ],
        assetAppLinks: [],
        descDraft: '',
        savingDesc: false,
        savingDep: false,
      },
    })
    await flushPromises()

    // Promote "Facturacion" on DB_A -> matches existing "Facturación" (no saveApplication call) with create_only: true!
    const promoteBtn = wrapper.find('[data-testid="logbook-promote-label-btn"]')
    expect(promoteBtn.exists()).toBe(true)
    await promoteBtn.trigger('click')

    // Switch selection to DB_B BEFORE link resolves!
    await wrapper.setProps({ selected: nodeB })
    linkDeferred.resolve([])
    await flushPromises()

    expect(saveApplication).not.toHaveBeenCalled()
    expect(saveApplicationAssets).toHaveBeenCalledWith(
      expect.objectContaining({
        application_id: 'app-fact',
        create_only: true,
      })
    )
    // Bookmark cleanup MUST target DB_A (not DB_B!) and keep DB_A's non-app tag.
    expect(upsertCatalogBookmark).toHaveBeenCalledTimes(1)
    expect(upsertCatalogBookmark).toHaveBeenCalledWith(
      expect.objectContaining({
        target_id: 'db-a',
        tags: ['finanzas'],
      })
    )
  })

  it('D13: LogbookView prompts before discarding unsaved description and guards slow save race', async () => {
    const saveDef = deferred<{
      id: string
      target_kind: string
      target_key: string
      notes: string
      source: string
      revision: number
      updated_at: string
    }>()
    const upsertAnnotation = vi.fn().mockImplementation(() => saveDef.promise)
    const mock = createFallbackMockApi()
    setApiOverride({
      ...mock,
      listServers: vi.fn().mockResolvedValue([
        {
          id: 'srv-1',
          name: 'SQL-1',
          engine: 'mssql',
          host: '10.0.0.1',
          port: 1433,
          auth_mode: 'sql',
          username: 'ro',
          tls_mode: 'true',
          trust_server_cert: false,
          save_password: false,
          has_saved_password: false,
          ro_override_allowed: false,
          last_audit_status: 'green',
          last_scanned_at: '2026-12-16T10:00:00Z',
          engine_version: '16',
          engine_major_version: 16,
          engine_edition: '',
          instance_name: '',
          default_db: 'master',
        },
      ]),
      listServerDatabases: vi.fn().mockResolvedValue([
        { id: 'db-1', server_id: 'srv-1', name: 'ERP', state: 'NOT_VISIBLE_IN_LAST_SCAN', accessible: false, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' },
        { id: 'db-2', server_id: 'srv-1', name: 'CRM', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' },
      ]),
      getLogbookOverview: vi.fn().mockResolvedValue({
        databases: [
          { server_id: 'srv-1', server_name: 'SQL-1', server_engine: 'mssql', database_id: 'db-1', database_name: 'ERP', canonical_key: 'srv-1/ERP', human_note: '', has_ai_draft: false, marker: '', database_state: 'NOT_VISIBLE_IN_LAST_SCAN', object_count: 1, routine_count: 0, documented_objects: 0, documented_columns: 0, documented_routines: 0, saved_query_count: 0, outgoing_dep_count: 0, incoming_dep_count: 0, updated_at: '' },
          { server_id: 'srv-1', server_name: 'SQL-1', server_engine: 'mssql', database_id: 'db-2', database_name: 'CRM', canonical_key: 'srv-1/CRM', human_note: '', has_ai_draft: false, marker: '', database_state: 'ONLINE', object_count: 1, routine_count: 0, documented_objects: 0, documented_columns: 0, documented_routines: 0, saved_query_count: 0, outgoing_dep_count: 0, incoming_dep_count: 0, updated_at: '' },
        ],
        active_database: {
          server_id: 'srv-1',
          server_name: 'SQL-1',
          server_engine: 'mssql',
          database_id: 'db-1',
          database_name: 'ERP',
          canonical_key: 'srv-1/ERP',
          human_note: '',
          ai_drafts: [],
          marker: '',
          database_state: 'NOT_VISIBLE_IN_LAST_SCAN',
          total_objects: 1,
          total_routines: 0,
          documented_object_count: 0,
          documented_column_count: 0,
          documented_routine_count: 0,
          undocumented_object_count: 1,
          undocumented_routine_count: 0,
          documented_objects: [],
          documented_columns: [],
          documented_routines: [],
          saved_queries: [],
          database_dependencies: [],
          incoming_dependencies: [],
        },
      }),
      deleteDatabase: vi.fn().mockResolvedValue(undefined),
      upsertAnnotation,
    })

    const wrapper = mount(LogbookView)
    await flushPromises()

    // D12 UI: NOT_VISIBLE_IN_LAST_SCAN badge & remove-from-catalog button are shown for ERP.
    expect(wrapper.find('[data-testid="overview-db-not-visible-badge-db-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="delete-missing-db-btn"]').exists()).toBe(true)

    // Switch to tree mode, edit ERP description without saving, click CRM -> unsaved modal appears!
    await wrapper.find('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()

    const descArea = wrapper.find('[data-testid="logbook-desc-input"]')
    expect(descArea.exists()).toBe(true)
    await descArea.setValue('Borrador sin guardar de ERP')

    const crmBtn = wrapper.findAll('button').find((b) => b.text().includes('CRM'))
    expect(crmBtn).toBeTruthy()
    await crmBtn!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="logbook-unsaved-modal"]').exists()).toBe(true)

    // Cancel keeps draft on ERP.
    await wrapper.find('[data-testid="logbook-unsaved-cancel-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logbook-unsaved-modal"]').exists()).toBe(false)
    expect((wrapper.find('[data-testid="logbook-desc-input"]').element as HTMLTextAreaElement).value).toBe('Borrador sin guardar de ERP')

    // Start slow save on ERP, then switch to CRM before save resolves -> ERP text must NOT overwrite CRM editor!
    await wrapper.find('[data-testid="logbook-save-desc-btn"]').trigger('click')
    await crmBtn!.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logbook-unsaved-modal"]').exists()).toBe(false)

    saveDef.resolve({
      id: 'ann-1',
      target_kind: 'database',
      target_key: 'srv-1/ERP',
      notes: 'Borrador sin guardar de ERP',
      source: 'human',
      revision: 1,
      updated_at: '2026-12-16T10:00:00Z',
    })
    await flushPromises()

    expect((wrapper.find('[data-testid="logbook-desc-input"]').element as HTMLTextAreaElement).value).toBe('')
  })

  it('D14: ExplorerView allows clearing an existing object note via deleteAnnotation', async () => {
    const deleteAnnotation = vi.fn().mockResolvedValue(undefined)
    const mock = createFallbackMockApi()
    setApiOverride({
      ...mock,
      getObjectDetail: vi.fn().mockResolvedValue({
        server: { id: 'srv-1', name: 'SQL-1', engine: 'mssql', host: '10.0.0.1' },
        database: { id: 'db-1', server_id: 'srv-1', name: 'ERP', state: 'ONLINE', accessible: true },
        object: { id: 'obj-1', database_id: 'db-1', schema_name: 'dbo', name: 'Orders', object_type: 'table', row_estimate: 10, description: '', is_encrypted: false, metadata_json: '', content_hash: '', last_seen_at: '' },
        columns: [],
        foreign_keys: [],
        annotations: [
          { id: 'ann-obj-1', target_kind: 'object', target_key: 'srv-1/ERP/dbo.Orders', notes: 'Nota anterior', source: 'human', revision: 1, updated_at: '' },
        ],
        annotation_key: 'srv-1/ERP/dbo.Orders',
        column_annotation_keys: {},
      }),
      searchCatalog: vi.fn().mockResolvedValue({
        objects: [{ id: 'obj-1', database_id: 'db-1', server_id: 'srv-1', server_name: 'SQL-1', database_name: 'ERP', schema_name: 'dbo', name: 'Orders', object_type: 'table', row_estimate: 10, description: '' }],
        columns: [],
        routines: [],
        annotations: [],
      }),
      deleteAnnotation,
    })

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()

    const objBtn = wrapper.findAll('button').find((b) => b.text().includes('dbo.Orders'))
    expect(objBtn).toBeTruthy()
    await objBtn!.trigger('click')
    await flushPromises()

    // Open Notes tab, clear object note textarea, click Save -> deleteAnnotation called!
    const notesTab = wrapper.find('[data-testid="explorer-detail-tab-notes"]')
    if (notesTab.exists()) await notesTab.trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="obj-note-input"]').setValue('')
    await wrapper.find('[data-testid="obj-note-save-btn"]').trigger('click')
    await flushPromises()

    expect(deleteAnnotation).toHaveBeenCalledWith('ann-obj-1')
  })

  it('B1 & B3: ApplicationsView discards stale detail responses and ApplicationAssetPickerModal surfaces errors, honest totals, and already-linked state', async () => {
    const detA = deferred<ApplicationDetailView>()
    const detB = deferred<ApplicationDetailView>()
    const appA = { id: 'app-a', name: 'App A', slug: 'app-a', kind: 'application', environment: '', criticality: 'high', lifecycle: 'active', owner: '', repo_url: '', tags: [], notes: '', asset_count: 0, created_at: '', updated_at: '' }
    const appB = { ...appA, id: 'app-b', name: 'App B', slug: 'app-b' }
    const emptySummary = { total_assets: 0, server_count: 0, database_count: 0, object_count: 0, routine_count: 0, principal_count: 0, external_count: 0, unresolved_count: 0, shared_asset_count: 0 }

    setApiOverride({
      ...createFallbackMockApi(),
      listApplications: vi.fn().mockResolvedValue([appA, appB]),
      getApplicationDetail: vi.fn().mockImplementation((id: string) => (id === 'app-a' ? detA.promise : detB.promise)),
    })

    const appWrapper = mount(ApplicationsView)
    await flushPromises()

    // Click App B while App A is still loading; resolve B first, then stale A -> App B must stay displayed!
    const btnB = appWrapper.findAll('button').find((b) => b.text().includes('App B'))
    expect(btnB).toBeTruthy()
    await btnB!.trigger('click')

    detB.resolve({ application: appB, assets: [], summary: emptySummary })
    await flushPromises()
    detA.resolve({ application: appA, assets: [], summary: emptySummary })
    await flushPromises()

    expect(appWrapper.find('h2, h3').exists()).toBe(true)
    expect(appWrapper.text()).toContain('App B')

    // B3: Picker surfaces error (instead of .catch(() => [])), shows honest 120/150 header, and disables already-linked assets.
    const manyObjects = Array.from({ length: 150 }, (_, i) => ({
      id: `o-${i}`,
      database_id: 'db-1',
      schema_name: 'dbo',
      name: `Table_${i}`,
      object_type: 'table',
      row_estimate: 0,
      description: '',
      is_encrypted: false,
      metadata_json: '',
      content_hash: '',
      last_seen_at: '',
    }))
    setApiOverride({
      ...createFallbackMockApi(),
      listServerDatabases: vi.fn().mockResolvedValue([
        { id: 'db-1', server_id: 'srv-1', name: 'ERP', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' },
      ]),
      listPrincipals: vi.fn().mockRejectedValue(new Error('principals timeout')),
      listDatabaseCatalog: vi.fn().mockResolvedValue({
        database: { id: 'db-1', server_id: 'srv-1', name: 'ERP', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' },
        objects: manyObjects,
        routines: [],
      }),
    })

    const picker = mount(ApplicationAssetPickerModal, {
      props: {
        open: false,
        applicationId: 'app-b',
        applicationName: 'App B',
        servers: [
          {
            id: 'srv-1',
            name: 'SQL-1',
            engine: 'mssql',
            host: '10.0.0.1',
            port: 1433,
            auth_mode: 'sql',
            username: 'ro',
            tls_mode: 'true',
            trust_server_cert: false,
            save_password: false,
            has_saved_password: false,
            ro_override_allowed: false,
            last_audit_status: 'green',
            last_scanned_at: '',
            engine_version: '',
            engine_major_version: 0,
            engine_edition: '',
            instance_name: '',
            default_db: '',
            last_audit_json: '',
            database_count: 1,
            scanning: false,
          },
        ],
        existingAssets: [
          {
            id: 'aa-1',
            application_id: 'app-b',
            asset_kind: 'database',
            asset_key: 'srv-1/ERP',
            display_name: 'ERP',
            usage_role: 'owner',
            notes: 'Keep my note',
            created_at: '',
            updated_at: '',
            resolved: true,
            shared_with_apps: [],
          },
        ],
      },
    })
    await picker.setProps({ open: true })
    await flushPromises()

    // Real error from listPrincipals is shown (not swallowed!).
    expect(picker.text()).toContain('principals timeout')
    // Already-linked DB checkbox is disabled.
    const dbCheck = picker.find('[data-testid="picker-db-check-db-1"]')
    expect((dbCheck.element as HTMLInputElement).disabled).toBe(true)

    // Browse DB catalog -> shows 120/150 and Show More button!
    await picker.find('[data-testid="picker-db-browse-db-1"]').trigger('click')
    await flushPromises()
    expect(picker.find('[data-testid="picker-objects-header"]').text()).toContain('120/150')
    expect(picker.find('[data-testid="picker-objects-more-btn"]').exists()).toBe(true)
  })
})
