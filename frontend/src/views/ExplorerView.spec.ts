import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ExplorerView from './ExplorerView.vue'
import { useAppStore } from '../stores/app'
import {
  resetApiOverride,
  setApiOverride,
  type ObjectDetail,
  type RoutineHit,
  type SearchResults,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function makeObjectDetail(): ObjectDetail {
  return {
    object: {
      id: 'obj-orders',
      database_id: 'db-1',
      schema_name: 'dbo',
      name: 'Orders',
      object_type: 'table',
      parent_object_id: '',
      row_estimate: 150000,
      description: 'Tabla maestra de pedidos comerciales',
      is_encrypted: false,
      metadata_json: '{}',
      content_hash: 'h1',
      last_seen_at: '2026-12-01T00:00:00Z',
    },
    database: {
      id: 'db-1',
      server_id: 'srv-1',
      name: 'CoreERP',
      state: 'ONLINE',
      accessible: true,
      owner: 'sa',
      collation: 'SQL_Latin1_General_CP1_CI_AS',
      size_mb: 500,
      metadata_json: '{}',
      last_seen_at: '2026-12-01T00:00:00Z',
    },
    server: {
      id: 'srv-1',
      name: 'Prod SQL 01',
      engine: 'mssql',
      engine_version: 'SQL Server 2019',
      engine_major_version: 15,
      engine_edition: 'Standard',
      host: '10.0.0.10',
      port: 1433,
      instance_name: '',
      default_db: 'CoreERP',
      auth_mode: 'sql',
      username: 'tejon_ro',
      tls_mode: 'true',
      trust_server_cert: true,
      save_password: true,
      has_saved_password: true,
      ro_override_allowed: false,
      last_audit_status: 'green',
      last_audit_json: '',
      last_scanned_at: '2026-12-01T00:00:00Z',
      database_count: 1,
      scanning: false,
    },
    columns: [
      {
        id: 'col-id',
        object_id: 'obj-orders',
        ordinal_pos: 1,
        name: 'OrderId',
        data_type: 'bigint',
        is_nullable: false,
        is_pk: true,
        default_expr: '',
        description: 'Identificador único del pedido',
        check_or_enum_values: '',
      },
      {
        id: 'col-status',
        object_id: 'obj-orders',
        ordinal_pos: 2,
        name: 'Status',
        data_type: 'varchar(20)',
        is_nullable: false,
        is_pk: false,
        default_expr: "'OPEN'",
        description: 'Estado operativo del pedido',
        check_or_enum_values: "CHECK (Status IN ('OPEN','CLOSED','VOID'))",
      },
    ],
    foreign_keys: [],
    annotations: [
      {
        id: 'ann-draft-1',
        target_kind: 'column',
        target_key: 'srv-1/CoreERP/dbo.Orders.Status',
        notes: 'Cambia a CLOSED tras conciliación nocturna',
        source: 'ai_draft',
        revision: 1,
        updated_at: '2026-12-01T00:00:00Z',
      },
    ],
  }
}

function createMockApi(overrides: Partial<TejonApi> = {}): TejonApi {
  const searchResults: SearchResults = {
    query: 'Orders',
    objects: [
      {
        ...makeObjectDetail().object,
        server_id: 'srv-1',
        server_name: 'Prod SQL 01',
        database_name: 'CoreERP',
      },
    ],
    columns: [],
    routines: [],
    annotations: [],
  }

  const hits: RoutineHit[] = [
    {
      routine_id: 'rt-close-order',
      schema_name: 'dbo',
      routine_name: 'sp_CloseOrder',
      routine_type: 'procedure',
      access_kind: 'WRITE',
      has_conditional_logic: true,
      snippets: ["IF @Balance = 0 UPDATE dbo.Orders SET Status = 'CLOSED' WHERE OrderId = @Id;"],
    },
  ]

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
    listServers: vi.fn().mockResolvedValue([makeObjectDetail().server]),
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
    searchCatalog: vi.fn().mockResolvedValue(searchResults),
    getObjectDetail: vi.fn().mockResolvedValue(makeObjectDetail()),
    getRoutineDetail: vi.fn().mockResolvedValue({
      id: 'rt-close-order',
      database_id: 'db-1',
      schema_name: 'dbo',
      name: 'sp_CloseOrder',
      routine_type: 'procedure',
      signature: 'dbo.sp_CloseOrder(@Id bigint)',
      description: 'Cierra pedidos conciliados',
      definition: 'SELECT * FROM [REMOTO].[Finanzas].[dbo].[Saldos];\nUPDATE dbo.Orders SET Status = \'CLOSED\';',
      is_encrypted: false,
      content_hash: 'rh-1',
      last_seen_at: '2026-12-01T00:00:00Z',
    }),
    findReferencingRoutines: vi.fn().mockResolvedValue(hits),
    listPrincipals: vi.fn().mockImplementation(async (_srvId: string, query: string) => {
      const all = [
        {
          id: 'p-alice',
          server_id: 'srv-1',
          database_id: 'db-1',
          name: 'alice',
          principal_type: 'SQL_LOGIN',
          is_superuser_or_sysadmin: false,
          is_disabled: false,
          metadata_json: '{}',
        },
        {
          id: 'p-admin',
          server_id: 'srv-1',
          database_id: '',
          name: 'sa_admin',
          principal_type: 'SQL_LOGIN',
          is_superuser_or_sysadmin: true,
          is_disabled: false,
          metadata_json: '{}',
        },
      ]
      const q = (query || '').trim().toLowerCase()
      return q ? all.filter((p) => p.name.toLowerCase().includes(q)) : all
    }),
    listServerDatabases: vi.fn().mockResolvedValue([makeObjectDetail().database]),
    queryPrincipalAccess: vi.fn().mockResolvedValue({
      principal: {
        id: 'p-alice',
        server_id: 'srv-1',
        database_id: 'db-1',
        name: 'alice',
        principal_type: 'SQL_LOGIN',
        is_superuser_or_sysadmin: false,
        is_disabled: false,
        metadata_json: '{}',
      },
      inherited_roles: [
        {
          id: 'p-role',
          server_id: 'srv-1',
          database_id: 'db-1',
          name: 'db_writer',
          principal_type: 'DATABASE_ROLE',
          is_superuser_or_sysadmin: false,
          is_disabled: false,
          metadata_json: '{}',
        },
      ],
      permissions: [
        {
          id: 'perm-1',
          server_id: 'srv-1',
          database_id: 'db-1',
          principal_id: 'p-role',
          scope_type: 'OBJECT',
          object_name: 'dbo.Orders',
          permission_name: 'UPDATE',
          state: 'GRANT',
        },
      ],
    }),
    queryTargetAccess: vi.fn().mockResolvedValue({
      server_id: 'srv-1',
      db_name: 'CoreERP',
      object_name: 'dbo.Orders',
      entries: [
        {
          principal: {
            id: 'p-alice',
            server_id: 'srv-1',
            database_id: 'db-1',
            name: 'alice',
            principal_type: 'SQL_LOGIN',
            is_superuser_or_sysadmin: false,
            is_disabled: false,
            metadata_json: '{}',
          },
          permission: {
            id: 'perm-1',
            server_id: 'srv-1',
            database_id: 'db-1',
            principal_id: 'p-role',
            scope_type: 'OBJECT',
            object_name: 'dbo.Orders',
            permission_name: 'UPDATE',
            state: 'GRANT',
          },
          via_role: 'db_writer',
        },
      ],
    }),
    upsertAnnotation: vi.fn().mockImplementation(async (req) => ({
      id: 'ann-1',
      target_kind: req.target_kind,
      target_key: req.target_key,
      notes: req.notes,
      source: req.source,
      revision: 2,
      updated_at: '2026-12-01T01:00:00Z',
    })),
    listAnnotations: vi.fn().mockResolvedValue([]),
    importAnnotationDraftsJSON: vi.fn().mockResolvedValue([]),
    eventsOn: vi.fn().mockReturnValue(() => {}),
    ...overrides,
  }
}

describe('Task 11: ExplorerView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('displays native description, CHECK/ENUM values, and referencing routines with WRITE and CONDICIONAL badges', async () => {
    setApiOverride(createMockApi())

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Tabla maestra de pedidos comerciales')
    expect(wrapper.text()).toContain('Estado operativo del pedido')
    expect(wrapper.text()).toContain("CHECK (Status IN ('OPEN','CLOSED','VOID'))")
    expect(wrapper.text()).toContain('SPs / Triggers que tocan esta tabla/columna')
    expect(wrapper.text()).toContain('sp_CloseOrder')
    expect(wrapper.text()).toContain('WRITE')
    expect(wrapper.text()).toContain('CONDICIONAL')
  })

  it('renders [borrador IA] badge until validated and allows editing/saving inline business notes', async () => {
    const upsertAnnotation = vi.fn().mockImplementation(async (req) => ({
      id: 'ann-draft-1',
      target_kind: req.target_kind,
      target_key: req.target_key,
      notes: req.notes,
      source: req.source,
      revision: 2,
      updated_at: '2026-12-01T01:00:00Z',
    }))
    setApiOverride(createMockApi({ upsertAnnotation }))

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('[borrador IA]')
    expect(wrapper.text()).toContain('Cambia a CLOSED tras conciliación nocturna')

    await wrapper.find('[data-testid="validate-ann-ann-draft-1"]').trigger('click')
    await flushPromises()

    expect(upsertAnnotation).toHaveBeenCalledWith(
      expect.objectContaining({
        target_kind: 'column',
        target_key: 'srv-1/CoreERP/dbo.Orders.Status',
        source: 'human',
      })
    )
    expect(wrapper.text()).not.toContain('[borrador IA]')

    await wrapper.find('[data-testid="obj-note-input"]').setValue('Regla confirmada con Finanzas')
    await wrapper.find('[data-testid="obj-note-save-btn"]').trigger('click')
    await flushPromises()

    expect(upsertAnnotation).toHaveBeenLastCalledWith(
      expect.objectContaining({
        target_kind: 'object',
        target_key: 'srv-1/CoreERP/dbo.Orders',
        notes: 'Regla confirmada con Finanzas',
        source: 'human',
      })
    )

    await wrapper.find('[data-testid="col-note-select"]').setValue('OrderId')
    await wrapper.find('[data-testid="col-note-input"]').setValue('PK del pedido')
    await wrapper.find('[data-testid="col-note-save-btn"]').trigger('click')
    await flushPromises()

    expect(upsertAnnotation).toHaveBeenLastCalledWith(
      expect.objectContaining({
        target_kind: 'column',
        target_key: 'srv-1/CoreERP/dbo.Orders.OrderId',
        notes: 'PK del pedido',
        source: 'human',
      })
    )
  })

  it('highlights external references in SP source viewer safely and supports dual permission lens', async () => {
    setApiOverride(createMockApi())

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="open-routine-rt-close-order"]').trigger('click')
    await flushPromises()

    const highlighted = wrapper.find('[data-testid="sp-ext-ref-highlight"]')
    expect(highlighted.exists()).toBe(true)
    expect(highlighted.text()).toContain('[REMOTO].[Finanzas].[dbo].[Saldos]')

    await wrapper.find('[data-testid="explorer-mode-permissions"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="lens-tab-target"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="target-server-select"] option[value="srv-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="target-db-select"] option[value="CoreERP"]').exists()).toBe(true)
    await wrapper.find('[data-testid="query-target-access-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('alice')
    expect(wrapper.text()).toContain('db_writer')

    await wrapper.find('[data-testid="lens-tab-principal"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="principal-server-select"]').setValue('srv-1')
    await wrapper.find('[data-testid="principal-search-input"]').setValue('alice')
    await flushPromises()

    const aliceBtn = wrapper.find('[data-testid="principal-option-p-alice"]')
    expect(aliceBtn.exists()).toBe(true)
    expect(wrapper.find('[data-testid="principal-option-p-admin"]').exists()).toBe(false)
    await aliceBtn.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('db_writer')
    expect(wrapper.text()).toContain('GRANT UPDATE')
  })

  it('imports AI annotation drafts from pasted JSON', async () => {
    const importAnnotationDraftsJSON = vi.fn().mockResolvedValue([
      {
        id: 'ann-imported-1',
        target_kind: 'column',
        target_key: 'srv-1/CoreERP/dbo.Orders.Status',
        notes: 'Importado desde LLM',
        source: 'ai_draft',
        revision: 1,
        updated_at: '2026-12-01T00:00:00Z',
      },
    ])
    setApiOverride(createMockApi({ importAnnotationDraftsJSON }))

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="import-drafts-toggle"]').trigger('click')
    await wrapper.find('[data-testid="import-drafts-textarea"]').setValue('[{"target_kind":"column","target_key":"srv-1/CoreERP/dbo.Orders.Status","notes":"Importado desde LLM"}]')
    await wrapper.find('[data-testid="import-drafts-btn"]').trigger('click')
    await flushPromises()

    expect(importAnnotationDraftsJSON).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('1 borrador(es) importados.')
  })

  it('ignores bare unscoped annotations on ExplorerView object detail', async () => {
    const detailWithUnscoped = makeObjectDetail()
    detailWithUnscoped.annotations = [
      {
        id: 'ann-bare-obj',
        target_kind: 'object',
        target_key: 'dbo.Orders',
        notes: 'Bare unscoped object note should be ignored',
        source: 'human',
        revision: 1,
        updated_at: '2026-12-01T00:00:00Z',
      },
      {
        id: 'ann-bare-col',
        target_kind: 'column',
        target_key: 'dbo.Orders.Status',
        notes: 'Bare unscoped col note should be ignored',
        source: 'human',
        revision: 1,
        updated_at: '2026-12-01T00:00:00Z',
      },
      {
        id: 'ann-scoped-obj',
        target_kind: 'object',
        target_key: 'srv-1/CoreERP/dbo.Orders',
        notes: 'Scoped object note should render',
        source: 'human',
        revision: 1,
        updated_at: '2026-12-01T00:00:00Z',
      },
    ]
    setApiOverride(
      createMockApi({
        getObjectDetail: vi.fn().mockResolvedValue(detailWithUnscoped),
      })
    )

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Scoped object note should render')
    expect(wrapper.text()).not.toContain('Bare unscoped object note should be ignored')
    expect(wrapper.text()).not.toContain('Bare unscoped col note should be ignored')
  })

  it('renders annotation-only search hits cleanly and pre-fills column note draft on selection', async () => {
    const searchCatalog = vi.fn().mockResolvedValue({
      query: 'conciliación',
      objects: [],
      columns: [],
      routines: [],
      annotations: [
        {
          id: 'ann-hit-1',
          target_kind: 'server',
          target_key: 'srv-1',
          notes: 'Regla global de conciliación nocturna',
          source: 'ai_draft',
          revision: 1,
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    })
    setApiOverride(createMockApi({ searchCatalog }))

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('conciliación')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()

    const annHitBtn = wrapper.find('[data-testid="search-hit-ann-ann-hit-1"]')
    expect(annHitBtn.exists()).toBe(true)
    expect(annHitBtn.text()).toContain('server: srv-1')
    expect(annHitBtn.text()).toContain('Regla global de conciliación nocturna')
    expect(annHitBtn.text()).toContain('[borrador IA]')

    await annHitBtn.trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="selected-annotation-hit-card"]').exists()).toBe(true)

    // Now select Orders and verify column note select pre-fills existing column annotation
    setApiOverride(createMockApi())
    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="col-note-select"]').setValue('Status')
    await flushPromises()
    expect((wrapper.find('[data-testid="col-note-input"]').element as HTMLInputElement).value).toBe(
      'Cambia a CLOSED tras conciliación nocturna'
    )

    await wrapper.find('[data-testid="col-note-select"]').setValue('OrderId')
    await flushPromises()
    expect((wrapper.find('[data-testid="col-note-input"]').element as HTMLInputElement).value).toBe('')
  })

  it('displays explicit notice when routine definition is encrypted at source', async () => {
    setApiOverride(
      createMockApi({
        getRoutineDetail: vi.fn().mockResolvedValue({
          id: 'rt-enc',
          database_id: 'db-1',
          schema_name: 'dbo',
          name: 'sp_Encriptado',
          routine_type: 'procedure',
          signature: '',
          description: 'Lógica protegida',
          definition: '',
          is_encrypted: true,
          content_hash: 'rh-enc',
          last_seen_at: '2026-12-01T00:00:00Z',
        }),
      })
    )

    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="open-routine-rt-close-order"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="routine-encrypted-badge"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="routine-encrypted-notice"]').text()).toContain('Definición encriptada en origen')
  })

  it('ignores stale out-of-order searchCatalog responses', async () => {
    let resolveSlow!: (val: SearchResults) => void
    let resolveFast!: (val: SearchResults) => void
    const searchCatalog = vi
      .fn()
      .mockReturnValueOnce(new Promise<SearchResults>((r) => { resolveSlow = r }))
      .mockReturnValueOnce(new Promise<SearchResults>((r) => { resolveFast = r }))

    setApiOverride(createMockApi({ searchCatalog }))
    const wrapper = mount(ExplorerView)
    await flushPromises()

    const input = wrapper.find('[data-testid="explorer-search-input"]')
    await input.setValue('old_term')
    await input.trigger('keyup.enter')
    await input.setValue('new_term')
    await input.trigger('keyup.enter')

    resolveFast({ query: 'new_term', objects: [], columns: [], routines: [], annotations: [] })
    await flushPromises()
    expect(wrapper.text()).toContain('new_term')

    resolveSlow({
      query: 'old_term',
      objects: [{ ...makeObjectDetail().object, id: 'obj-stale', name: 'StaleTable', server_id: 'srv-1', server_name: 'S', database_name: 'D' }],
      columns: [],
      routines: [],
      annotations: [],
    })
    await flushPromises()
    expect(wrapper.text()).not.toContain('StaleTable')
    expect(wrapper.text()).toContain('new_term')
  })

  it('bookmarks SPs, shows direct access accounts inline, and opens RO query drafts from SPs', async () => {
    const queryTargetAccess = vi.fn().mockResolvedValue({
      server_id: 'srv-1',
      db_name: 'CoreERP',
      object_name: 'dbo.sp_CloseOrder',
      entries: [
        {
          principal: {
            id: 'prin-exec',
            server_id: 'srv-1',
            database_id: 'db-1',
            name: 'app_orders_svc',
            principal_type: 'SQL_USER',
            is_superuser_or_sysadmin: false,
            is_disabled: false,
            metadata_json: '{}',
          },
          permission: {
            id: 'perm-exec',
            server_id: 'srv-1',
            database_id: 'db-1',
            principal_id: 'prin-exec',
            scope_type: 'OBJECT_OR_COLUMN',
            object_name: 'dbo.sp_CloseOrder',
            permission_name: 'EXECUTE',
            state: 'GRANT',
          },
          via_role: 'db_executor',
        },
      ],
    })
    const upsertCatalogBookmark = vi.fn().mockImplementation(async (rec) => ({
      ...rec,
      id: 'bm-rt-1',
    }))
    const listCatalogBookmarks = vi.fn().mockResolvedValue([])

    setApiOverride(
      createMockApi({
        queryTargetAccess,
        upsertCatalogBookmark,
        listCatalogBookmarks,
      })
    )

    const appStore = useAppStore()
    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="open-routine-rt-close-order"]').trigger('click')
    await flushPromises()

    // Inline access permissions for the SP must be displayed
    expect(queryTargetAccess).toHaveBeenCalledWith('srv-1', 'CoreERP', 'dbo.sp_CloseOrder')
    const accessText = wrapper.find('[data-testid="routine-access-panel"]').text()
    expect(accessText).toContain('app_orders_svc')
    expect(accessText).toContain('EXECUTE')
    expect(accessText).toContain('db_executor')

    // Favorite / bookmark toggle updates ExplorerBookmarksPanel
    await wrapper.find('[data-testid="bookmark-fav-routine"]').trigger('click')
    await flushPromises()
    expect(upsertCatalogBookmark).toHaveBeenCalledWith(
      expect.objectContaining({
        target_kind: 'routine',
        target_id: 'rt-close-order',
        is_favorite: true,
      })
    )
    expect(wrapper.find('[data-testid="explorer-bookmarks-panel"]').text()).toContain('dbo.sp_CloseOrder')

    // Clicking "Crear consulta RO" navigates to queries with prefilled draft & recommended account
    await wrapper.find('[data-testid="routine-create-query-btn"]').trigger('click')
    expect(appStore.activeTab).toBe('queries')
    expect(appStore.pendingQueryDraft).toEqual(
      expect.objectContaining({
        serverId: 'srv-1',
        databaseId: 'db-1',
        databaseName: 'CoreERP',
        relatedRoutineId: 'rt-close-order',
        recommendedAccount: 'app_orders_svc',
      })
    )
  })

  it('matches canonical annotation hits strictly by server+db and never falls back to res.objects[0]', async () => {
    const getObjectDetail = vi.fn().mockResolvedValue(makeObjectDetail())
    const searchCatalog = vi.fn().mockResolvedValue({
      query: 'Orders',
      objects: [
        {
          id: 'obj-wrong-server',
          database_id: 'db-other',
          server_id: 'srv-other',
          server_name: 'OTHER-SRV',
          database_name: 'OtherDB',
          schema_name: 'dbo',
          name: 'Orders',
          object_type: 'table',
          parent_object_id: '',
          row_estimate: 10,
          description: '',
          is_encrypted: false,
          metadata_json: '',
          content_hash: '',
          last_seen_at: '',
        },
      ],
      columns: [],
      routines: [],
      annotations: [
        {
          id: 'ann-strict-1',
          target_kind: 'object',
          target_key: 'srv-1/CoreERP/dbo.Orders',
          notes: 'Scoped note for srv-1 CoreERP only',
          source: 'human',
          revision: 1,
          updated_at: '2026-12-01T00:00:00Z',
        },
      ],
    })
    setApiOverride(createMockApi({ searchCatalog, getObjectDetail }))

    const wrapper = mount(ExplorerView)
    await flushPromises()
    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()

    getObjectDetail.mockClear()
    await wrapper.find('[data-testid="search-hit-ann-ann-strict-1"]').trigger('click')
    await flushPromises()

    // Must NOT fall back to res.objects[0] (srv-other / OtherDB)
    expect(getObjectDetail).not.toHaveBeenCalled()
  })

  it('B4: preserves unsaved object and column note drafts on catalogVersion reload for the same object', async () => {
    const { useServersStore } = await import('../stores/servers')
    setApiOverride(createMockApi())
    const wrapper = mount(ExplorerView)
    await flushPromises()

    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="col-note-select"]').setValue('OrderId')
    await wrapper.find('[data-testid="col-note-input"]').setValue('Borrador columna sin guardar')
    await wrapper.find('[data-testid="obj-note-input"]').setValue('Borrador tabla sin guardar')
    await flushPromises()

    const serversStore = useServersStore()
    serversStore.bumpCatalogVersion()
    await flushPromises()

    expect((wrapper.find('[data-testid="obj-note-input"]').element as HTMLTextAreaElement).value).toBe(
      'Borrador tabla sin guardar'
    )
    expect((wrapper.find('[data-testid="col-note-select"]').element as HTMLSelectElement).value).toBe(
      'OrderId'
    )
    expect((wrapper.find('[data-testid="col-note-input"]').element as HTMLInputElement).value).toBe(
      'Borrador columna sin guardar'
    )
  })

  it('shows quick offline catalog by default with system DB separation and direct navigation', async () => {
    const dbUser = makeObjectDetail().database
    const dbMaster = {
      ...dbUser,
      id: 'db-master',
      name: 'master',
    }
    const listServerDatabases = vi.fn().mockResolvedValue([dbMaster, dbUser])
    const listDatabaseCatalog = vi.fn().mockImplementation(async (dbId: string) => ({
      database: dbId === 'db-master' ? dbMaster : dbUser,
      objects:
        dbId === 'db-master'
          ? []
          : [
              makeObjectDetail().object,
              {
                ...makeObjectDetail().object,
                id: 'obj-child-part',
                name: 'Orders_2025',
                parent_object_id: 'obj-orders',
              },
            ],
      routines:
        dbId === 'db-master'
          ? []
          : [
              {
                id: 'rt-close-order',
                database_id: 'db-1',
                schema_name: 'dbo',
                name: 'sp_CloseOrder',
                routine_type: 'procedure',
                signature: 'dbo.sp_CloseOrder(@Id bigint)',
                description: 'Cierra pedidos conciliados',
                definition: 'SELECT 1',
                is_encrypted: false,
                content_hash: 'rh-1',
                last_seen_at: '2026-12-01T00:00:00Z',
              },
            ],
    }))

    setApiOverride(createMockApi({ listServerDatabases, listDatabaseCatalog }))

    const wrapper = mount(ExplorerView)
    await flushPromises()

    const quickCard = wrapper.find('[data-testid="explorer-quick-catalog"]')
    expect(quickCard.exists()).toBe(true)
    expect(quickCard.find('[data-testid="quick-catalog-db-db-1"]').exists()).toBe(true)
    // System DB is collapsed by default
    expect(quickCard.find('[data-testid="quick-catalog-db-db-master"]').exists()).toBe(false)
    await quickCard.find('[data-testid="quick-catalog-system-dbs-toggle"]').trigger('click')
    expect(quickCard.find('[data-testid="quick-catalog-db-db-master"]').exists()).toBe(true)

    // Primary table and routine show immediately without typing a search query; child object excluded
    expect(quickCard.find('[data-testid="quick-catalog-obj-obj-orders"]').exists()).toBe(true)
    expect(quickCard.find('[data-testid="quick-catalog-obj-obj-child-part"]').exists()).toBe(false)
    expect(quickCard.find('[data-testid="quick-catalog-rt-rt-close-order"]').exists()).toBe(true)

    // Clicking table opens object detail directly and back button restores quick catalog
    await quickCard.find('[data-testid="quick-catalog-obj-obj-orders"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Tabla maestra de pedidos comerciales')
    expect(wrapper.find('[data-testid="explorer-quick-catalog"]').exists()).toBe(false)

    await wrapper.find('[data-testid="explorer-back-to-catalog-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="explorer-quick-catalog"]').exists()).toBe(true)

    // Clicking SP from quick catalog opens routine viewer directly
    await wrapper.find('[data-testid="quick-catalog-rt-rt-close-order"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="sp-ext-ref-highlight"]').exists()).toBe(true)
    const highlights = wrapper.findAll('[data-testid="sp-ext-ref-highlight"]').length
    expect(wrapper.find('[data-testid="routine-source-meta"]').text()).toContain(String(highlights))
    expect(wrapper.find('[data-testid="routine-copy-sql-btn"]').exists()).toBe(true)
  })

  it('hides system principals by default, localizes types, and shows permission results in wide right panel', async () => {
    const listPrincipals = vi.fn().mockImplementation(async (_srvId: string, query: string) => {
      const all = [
        {
          id: 'p-sys',
          server_id: 'srv-1',
          database_id: '',
          name: '##MS_DatabaseConnector##',
          principal_type: 'SERVER_ROLE',
          is_superuser_or_sysadmin: false,
          is_disabled: false,
          metadata_json: '{}',
        },
        {
          id: 'p-alice',
          server_id: 'srv-1',
          database_id: 'db-1',
          name: 'alice',
          principal_type: 'SQL_LOGIN',
          is_superuser_or_sysadmin: false,
          is_disabled: false,
          metadata_json: '{}',
        },
      ]
      const q = (query || '').trim().toLowerCase()
      return q ? all.filter((p) => p.name.toLowerCase().includes(q)) : all
    })

    setApiOverride(createMockApi({ listPrincipals }))

    const wrapper = mount(ExplorerView)
    await flushPromises()
    await wrapper.find('[data-testid="explorer-mode-permissions"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="principal-option-p-sys"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="principal-option-p-alice"]').exists()).toBe(true)
    const toggle = wrapper.find('[data-testid="lens-hide-system-toggle"]')
    expect(toggle.exists()).toBe(true)
    expect(wrapper.text()).toContain('Ocultar cuentas de sistema (1)')

    await toggle.setValue(false)
    await flushPromises()
    const sysBtn = wrapper.find('[data-testid="principal-option-p-sys"]')
    expect(sysBtn.exists()).toBe(true)
    expect(sysBtn.text()).toContain('Rol servidor')

    await wrapper.find('[data-testid="principal-option-p-alice"]').trigger('click')
    await flushPromises()

    const resultsCard = wrapper.find('[data-testid="permission-results-card"]')
    expect(resultsCard.exists()).toBe(true)
    expect(resultsCard.text()).toContain('Permisos efectivos de alice')
    expect(resultsCard.text()).toContain('GRANT UPDATE')
    expect(resultsCard.text()).toContain('db_writer')

    await wrapper.find('[data-testid="close-permission-results-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="permission-results-card"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="explorer-permissions-empty"]').exists()).toBe(true)
    await wrapper.find('[data-testid="explorer-mode-catalog"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="explorer-quick-catalog"]').exists()).toBe(true)
  })

  it('renders colored marker badges instead of raw #marker:* tags in bookmarks panel', async () => {
    const listCatalogBookmarks = vi.fn().mockResolvedValue([
      {
        id: 'bm-1',
        target_kind: 'object',
        target_id: 'obj-orders',
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'dbo.Orders',
        group_name: 'Ventas',
        tags: ['marker:critical', 'facturacion'],
        is_favorite: true,
        recommended_account: 'tejon_ro',
        notes: 'Tabla principal',
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      },
    ])
    setApiOverride(createMockApi({ listCatalogBookmarks }))

    const wrapper = mount(ExplorerView)
    await flushPromises()

    const panel = wrapper.find('[data-testid="explorer-bookmarks-panel"]')
    expect(panel.find('[data-testid="bookmark-marker-badge"]').text()).toBe('Crítico')
    expect(panel.text()).toContain('#facturacion')
    expect(panel.text()).not.toContain('#marker:critical')
  })

  it('creates dialect SELECT drafts from object detail, opens SP in Logbook, shows declared deps, and filters marked items in quick catalog', async () => {
    const dbUser = makeObjectDetail().database
    setApiOverride(
      createMockApi({
        listDatabaseCatalog: vi.fn().mockResolvedValue({
          database: dbUser,
          objects: [
            makeObjectDetail().object,
            {
              ...makeObjectDetail().object,
              id: 'obj-other',
              name: 'OtherLogs',
            },
          ],
          routines: [
            {
              id: 'rt-close-order',
              database_id: 'db-1',
              schema_name: 'dbo',
              name: 'sp_CloseOrder',
              routine_type: 'procedure',
              signature: 'dbo.sp_CloseOrder(@Id bigint)',
              description: '',
              definition: 'SELECT 1',
              is_encrypted: false,
              content_hash: 'rh-1',
              last_seen_at: '2026-12-01T00:00:00Z',
            },
          ],
        }),
        listCatalogBookmarks: vi.fn().mockResolvedValue([
          {
            id: 'bm-obj',
            target_kind: 'object',
            target_id: 'obj-orders',
            server_id: 'srv-1',
            database_id: 'db-1',
            label: 'dbo.Orders',
            group_name: '',
            tags: ['marker:important'],
            is_favorite: true,
            recommended_account: '',
            notes: '',
            created_at: '',
            updated_at: '',
          },
        ]),
        listCatalogDependencies: vi.fn().mockResolvedValue([
          {
            id: 'dep-1',
            source_kind: 'object',
            source_key: 'srv-1/CoreERP/dbo.Orders',
            target_kind: 'external',
            target_key: 'ERP Legacy API',
            notes: 'Sincronización nocturna',
            created_at: '',
            updated_at: '',
          },
        ]),
      })
    )

    const appStore = useAppStore()
    const wrapper = mount(ExplorerView)
    await flushPromises()

    // Toggle "Solo marcados (1)" in quick catalog filters to bookmarked Orders only
    await wrapper.find('[data-testid="quick-catalog-marked-only"]').trigger('click')
    expect(wrapper.find('[data-testid="quick-catalog-obj-obj-orders"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="quick-catalog-obj-obj-other"]').exists()).toBe(false)

    // Open Orders -> declared Logbook dependency & dialect SELECT draft
    await wrapper.find('[data-testid="quick-catalog-obj-obj-orders"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="explorer-declared-deps"]').text()).toContain('ERP Legacy API')

    await wrapper.find('[data-testid="explorer-create-query-btn"]').trigger('click')
    expect(appStore.activeTab).toBe('queries')
    expect(appStore.pendingQueryDraft?.sqlText).toBe('SELECT TOP 100 * FROM [dbo].[Orders];')

    // Return to Explorer, open SP and jump to Bitácora
    appStore.setActiveTab('explorer')
    await wrapper.find('[data-testid="open-routine-rt-close-order"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="routine-open-logbook-btn"]').trigger('click')
    expect(appStore.activeTab).toBe('logbook')
    expect(appStore.pendingLogbookTarget).toEqual(
      expect.objectContaining({
        kind: 'routine',
        routineId: 'rt-close-order',
      })
    )
  })

  it('filters quick catalog and bookmarks panel by a specific marker type and clears the filter', async () => {
    const base = makeObjectDetail()
    const bookmark = (targetId: string, tags: string[], isFavorite: boolean) => ({
      id: `bm-${targetId}`,
      target_kind: 'object',
      target_id: targetId,
      server_id: 'srv-1',
      database_id: 'db-1',
      label: targetId,
      group_name: '',
      tags,
      is_favorite: isFavorite,
      recommended_account: '',
      notes: '',
      created_at: '',
      updated_at: '',
    })
    setApiOverride(
      createMockApi({
        listDatabaseCatalog: vi.fn().mockResolvedValue({
          database: base.database,
          objects: [base.object, { ...base.object, id: 'obj-other', name: 'OtherLogs' }],
          routines: [],
        }),
        listCatalogBookmarks: vi.fn().mockResolvedValue([
          bookmark('obj-orders', ['marker:important'], true),
          bookmark('obj-other', ['marker:critical'], false),
        ]),
      })
    )

    const wrapper = mount(ExplorerView)
    await flushPromises()

    const orders = () => wrapper.find('[data-testid="quick-catalog-obj-obj-orders"]').exists()
    const other = () => wrapper.find('[data-testid="quick-catalog-obj-obj-other"]').exists()

    const critical = wrapper.find('[data-testid="quick-catalog-marker-critical"]')
    expect(critical.text()).toContain('Crítico (1)')
    expect(critical.attributes('aria-pressed')).toBe('false')
    // Marker types nobody uses in this database are not offered
    expect(wrapper.find('[data-testid="quick-catalog-marker-review"]').exists()).toBe(false)

    await critical.trigger('click')
    expect(critical.attributes('aria-pressed')).toBe('true')
    expect([orders(), other()]).toEqual([false, true])

    await wrapper.find('[data-testid="quick-catalog-marker-favorite"]').trigger('click')
    expect([orders(), other()]).toEqual([true, false])

    await wrapper.find('[data-testid="quick-catalog-marker-clear"]').trigger('click')
    expect([orders(), other()]).toEqual([true, true])

    // Same chips in the bookmarks panel, without the redundant "only marked" one
    expect(wrapper.find('[data-testid="bookmarks-marked-only"]').exists()).toBe(false)
    await wrapper.find('[data-testid="bookmarks-marker-critical"]').trigger('click')
    expect(wrapper.find('[data-testid="bookmark-hit-obj-other"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="bookmark-hit-obj-orders"]').exists()).toBe(false)
  })

  it('caps large catalogs and column lists with show-more and narrows by schema, type and text', async () => {
    const base = makeObjectDetail()
    const objects = Array.from({ length: 250 }, (_, i) => ({
      ...base.object,
      id: `obj-${i}`,
      name: `T${String(i).padStart(3, '0')}`,
      schema_name: i < 200 ? 'dbo' : 'sales',
      object_type: i >= 240 ? 'view' : 'table',
    }))
    const columns = Array.from({ length: 150 }, (_, i) => ({
      ...base.columns[0],
      id: `col-${i}`,
      name: `Col${String(i).padStart(3, '0')}`,
      is_pk: false,
    }))
    const listDatabaseCatalog = vi.fn().mockResolvedValue({ database: base.database, objects, routines: [] })
    setApiOverride(
      createMockApi({
        listDatabaseCatalog,
        getObjectDetail: vi.fn().mockResolvedValue({ ...base, columns }),
        findReferencingRoutines: vi.fn().mockResolvedValue([]),
      })
    )

    const wrapper = mount(ExplorerView)
    await flushPromises()

    const rows = () => wrapper.findAll('[data-testid^="quick-catalog-obj-obj-"]')
    expect(rows()).toHaveLength(100)
    expect(wrapper.text()).toContain('Mostrando 100 de 250')
    await wrapper.find('[data-testid="quick-catalog-obj-more"]').trigger('click')
    expect(rows()).toHaveLength(200)

    await wrapper.find('[data-testid="quick-catalog-schema-filter"]').setValue('sales')
    expect(rows()).toHaveLength(50)
    await wrapper.find('[data-testid="quick-catalog-type-filter"]').setValue('view')
    expect(rows()).toHaveLength(10)
    await wrapper.find('[data-testid="quick-catalog-filter-input"]').setValue('no-such-table')
    expect(wrapper.find('[data-testid="quick-catalog-no-hits"]').exists()).toBe(true)
    await wrapper.find('[data-testid="quick-catalog-clear-filters"]').trigger('click')
    expect(rows()).toHaveLength(100)

    await wrapper.find('[data-testid="quick-catalog-schema-filter"]').setValue('sales')
    await wrapper.find('[data-testid="quick-catalog-obj-obj-200"]').trigger('click')
    await flushPromises()
    const columnRows = () => wrapper.findAll('tbody tr')
    expect(columnRows()).toHaveLength(100)
    await wrapper.find('[data-testid="explorer-detail-columns-more"]').trigger('click')
    expect(columnRows()).toHaveLength(150)
    await wrapper.find('[data-testid="explorer-detail-column-filter"]').setValue('Col14')
    expect(columnRows()).toHaveLength(10)

    // Going back keeps the catalog position: same schema filter, no reload
    await wrapper.find('[data-testid="explorer-back-to-catalog-btn"]').trigger('click')
    await flushPromises()
    const schemaSelect = wrapper.find('[data-testid="quick-catalog-schema-filter"]')
    expect((schemaSelect.element as HTMLSelectElement).value).toBe('sales')
    expect(rows()).toHaveLength(50)
    expect(listDatabaseCatalog).toHaveBeenCalledTimes(1)
  })

  it('switches cleanly across Explorer top modes, object detail sub-tabs, and import modal', async () => {
    const getServerActivity = vi.fn().mockResolvedValue({
      stats: [],
      routine_captured_at: '2026-12-12T12:00:00Z',
      job_captured_at: '2026-12-12T12:00:00Z',
      usage_captured_at: '2026-12-12T12:00:00Z',
      database_usage: [],
      table_usage: [],
    })
    setApiOverride(createMockApi({ getServerActivity }))

    const wrapper = mount(ExplorerView)
    await flushPromises()

    // Mode 2: Activity & Last Use renders expanded directly without accordion toggle
    await wrapper.find('[data-testid="explorer-mode-activity"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="server-activity-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="server-activity-toggle"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="server-activity-tab-database"]').exists()).toBe(true)

    // Mode 3: Identify DB from code
    await wrapper.find('[data-testid="explorer-mode-matcher"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="db-matcher-panel"]').exists()).toBe(true)

    // Mode 1: Catalog & Search with 4 object detail sub-tabs
    await wrapper.find('[data-testid="explorer-mode-catalog"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="explorer-search-input"]').setValue('Orders')
    await wrapper.find('[data-testid="explorer-search-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="search-hit-obj-obj-orders"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="explorer-detail-tab-columns"]').attributes('aria-selected')).toBe('true')
    await wrapper.find('[data-testid="explorer-detail-tab-routines"]').trigger('click')
    expect(wrapper.find('[data-testid="explorer-detail-tab-routines"]').attributes('aria-selected')).toBe('true')
    await wrapper.find('[data-testid="explorer-detail-tab-notes"]').trigger('click')
    expect(wrapper.find('[data-testid="explorer-detail-tab-notes"]').attributes('aria-selected')).toBe('true')

    // Import JSON modal opens and closes cleanly
    await wrapper.find('[data-testid="import-drafts-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="import-drafts-modal"]').exists()).toBe(true)
    await wrapper.find('[data-testid="import-drafts-close-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="import-drafts-modal"]').exists()).toBe(false)
  })

  it('opens database bookmarks in quick catalog without object-not-found and lets users dismiss or remove stale bookmarks', async () => {
    const deleteCatalogBookmark = vi.fn().mockResolvedValue(undefined)
    const listServerDatabases = vi.fn().mockResolvedValue([
      {
        id: 'db-sales',
        server_id: 'srv-1',
        name: 'Ventas',
        state: 'ONLINE',
        accessible: true,
        owner: 'dbo',
        collation: '',
        size_mb: 12,
        metadata_json: '{}',
        last_seen_at: '2026-12-15T00:00:00Z',
      },
    ])
    const listDatabaseCatalog = vi.fn().mockResolvedValue({
      database: {
        id: 'db-sales',
        server_id: 'srv-1',
        name: 'Ventas',
        state: 'ONLINE',
        accessible: true,
        owner: 'dbo',
        collation: '',
        size_mb: 12,
        metadata_json: '{}',
        last_seen_at: '2026-12-15T00:00:00Z',
      },
      objects: [],
      routines: [],
    })
    const listCatalogBookmarks = vi.fn().mockResolvedValue([
      {
        id: 'bm-db-1',
        target_kind: 'database',
        target_id: 'db-sales',
        server_id: 'srv-1',
        database_id: 'db-sales',
        label: 'Ventas',
        group_name: '',
        tags: ['status:active'],
        is_favorite: false,
        recommended_account: '',
        notes: '',
        created_at: '2026-12-15T00:00:00Z',
        updated_at: '2026-12-15T00:00:00Z',
      },
      {
        id: 'bm-db-stale',
        target_kind: 'database',
        target_id: 'db-deleted',
        server_id: 'srv-1',
        database_id: 'db-deleted',
        label: 'BorradaDB',
        group_name: '',
        tags: [],
        is_favorite: false,
        recommended_account: '',
        notes: '',
        created_at: '2026-12-15T00:00:00Z',
        updated_at: '2026-12-15T00:00:00Z',
      },
    ])
    const getObjectDetail = vi.fn()
    setApiOverride(
      createMockApi({
        listServerDatabases,
        listDatabaseCatalog,
        listCatalogBookmarks,
        deleteCatalogBookmark,
        getObjectDetail,
      })
    )

    const wrapper = mount(ExplorerView)
    await flushPromises()

    // Clicking valid DB bookmark focuses quick catalog instead of calling getObjectDetail
    await wrapper.find('[data-testid="bookmark-hit-db-sales"]').trigger('click')
    await flushPromises()
    expect(getObjectDetail).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="explorer-error-banner"]').exists()).toBe(false)

    // Clicking stale DB bookmark shows dismissible banner with 1-click remove stale bookmark
    await wrapper.find('[data-testid="bookmark-hit-db-deleted"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="explorer-error-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="explorer-remove-stale-bookmark-btn"]').exists()).toBe(true)

    // Dismissing hides banner immediately
    await wrapper.find('[data-testid="explorer-dismiss-error-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="explorer-error-banner"]').exists()).toBe(false)

    // Re-trigger and remove stale bookmark cleanly
    await wrapper.find('[data-testid="bookmark-hit-db-deleted"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="explorer-remove-stale-bookmark-btn"]').trigger('click')
    await flushPromises()
    expect(deleteCatalogBookmark).toHaveBeenCalledWith('database', 'db-deleted')
    expect(wrapper.find('[data-testid="explorer-error-banner"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="bookmark-hit-db-deleted"]').exists()).toBe(false)
  })

  it('organizes bookmarks in collapsible groups with filter chips, group rename preserving tags, and inline move', async () => {
    const upsertCatalogBookmark = vi.fn().mockImplementation(async (rec) => ({ ...rec, updated_at: '2026-12-15T12:00:00Z' }))
    const listCatalogBookmarks = vi.fn().mockResolvedValue([
      {
        id: 'bm-v1',
        target_kind: 'object',
        target_id: 'obj-orders',
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'dbo.Orders',
        group_name: 'Ventas',
        tags: ['marker:critical', 'erp'],
        is_favorite: true,
        recommended_account: '',
        notes: '',
        created_at: '',
        updated_at: '',
      },
      {
        id: 'bm-f1',
        target_kind: 'routine',
        target_id: 'rt-close',
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'dbo.sp_Close',
        group_name: 'Finanzas',
        tags: [],
        is_favorite: true,
        recommended_account: '',
        notes: '',
        created_at: '',
        updated_at: '',
      },
      {
        id: 'bm-u1',
        target_kind: 'object',
        target_id: 'obj-misc',
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'dbo.Misc',
        group_name: '',
        tags: [],
        is_favorite: false,
        recommended_account: '',
        notes: '',
        created_at: '',
        updated_at: '',
      },
    ])
    setApiOverride(createMockApi({ listCatalogBookmarks, upsertCatalogBookmark }))

    const wrapper = mount(ExplorerView)
    await flushPromises()

    // All 3 folders exist and start expanded
    expect(wrapper.find('[data-testid="bookmark-group-ventas"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="bookmark-group-finanzas"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="bookmark-group-__ungrouped__"]').exists()).toBe(true)

    // Group chip narrows to Ventas only
    await wrapper.find('[data-testid="bookmarks-group-chip-Ventas"]').trigger('click')
    expect(wrapper.find('[data-testid="bookmark-hit-obj-orders"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="bookmark-hit-rt-close"]').exists()).toBe(false)
    await wrapper.find('[data-testid="bookmarks-group-chip-all"]').trigger('click')

    // Collapsing a folder hides its items
    await wrapper.find('[data-testid="bookmark-group-toggle-finanzas"]').trigger('click')
    expect(wrapper.find('[data-testid="bookmark-hit-rt-close"]').exists()).toBe(false)
    await wrapper.find('[data-testid="bookmark-group-toggle-finanzas"]').trigger('click')
    expect(wrapper.find('[data-testid="bookmark-hit-rt-close"]').exists()).toBe(true)

    // Renaming Ventas -> Comercial preserves marker:critical tag
    await wrapper.find('[data-testid="bookmark-group-rename-Ventas"]').trigger('click')
    await wrapper.find('[data-testid="bookmark-group-rename-input"]').setValue('Comercial')
    await wrapper.find('[data-testid="bookmark-group-rename-save"]').trigger('submit')
    await flushPromises()
    expect(upsertCatalogBookmark).toHaveBeenCalledWith(
      expect.objectContaining({
        id: 'bm-v1',
        group_name: 'Comercial',
        tags: ['marker:critical', 'erp'],
      })
    )

    // Moving ungrouped item inline into Finanzas
    await wrapper.find('[data-testid="bookmark-move-group-obj-misc"]').trigger('click')
    await wrapper.find('[data-testid="bookmark-move-group-input"]').setValue('Finanzas')
    await wrapper.find('[data-testid="bookmark-move-group-save"]').trigger('submit')
    await flushPromises()
    expect(upsertCatalogBookmark).toHaveBeenCalledWith(
      expect.objectContaining({
        id: 'bm-u1',
        group_name: 'Finanzas',
      })
    )
  })

  it('separates accounts vs roles in PermissionLensPanel and groups permissions with plain-language meanings', async () => {
    const listPrincipals = vi.fn().mockResolvedValue([
      {
        id: 'p-alice',
        server_id: 'srv-1',
        database_id: '',
        name: 'alice',
        principal_type: 'SQL_LOGIN',
        is_superuser_or_sysadmin: false,
        is_disabled: false,
        metadata_json: '{}',
      },
      {
        id: 'p-role-ro',
        server_id: 'srv-1',
        database_id: 'db-1',
        name: 'rol_consulta',
        principal_type: 'DATABASE_ROLE',
        is_superuser_or_sysadmin: false,
        is_disabled: false,
        metadata_json: '{}',
      },
    ])
    const queryPrincipalAccess = vi.fn().mockResolvedValue({
      principal: {
        id: 'p-alice',
        server_id: 'srv-1',
        database_id: '',
        name: 'alice',
        principal_type: 'SQL_LOGIN',
        is_superuser_or_sysadmin: false,
        is_disabled: false,
        metadata_json: '{}',
      },
      inherited_roles: [
        {
          id: 'r-reader',
          server_id: 'srv-1',
          database_id: 'db-1',
          name: 'db_datareader',
          principal_type: 'DATABASE_ROLE',
          is_superuser_or_sysadmin: false,
          is_disabled: false,
          metadata_json: '{}',
        },
      ],
      permissions: [
        { id: 'perm-1', server_id: 'srv-1', database_id: 'db-1', principal_id: 'p-alice', scope_type: 'OBJECT', object_name: 'dbo.Orders', permission_name: 'UPDATE', state: 'GRANT' },
        { id: 'perm-2', server_id: 'srv-1', database_id: 'db-1', principal_id: 'p-alice', scope_type: 'OBJECT', object_name: 'dbo.Orders', permission_name: 'SELECT', state: 'GRANT' },
      ],
    })
    const queryTargetAccess = vi.fn().mockResolvedValue({
      server_id: 'srv-1',
      db_name: 'CoreERP',
      object_name: 'dbo.Orders',
      entries: [
        {
          principal: { id: 'p-alice', server_id: 'srv-1', database_id: '', name: 'alice', principal_type: 'SQL_LOGIN', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{}' },
          permission: { id: 'tp-1', server_id: 'srv-1', database_id: 'db-1', principal_id: 'p-alice', scope_type: 'OBJECT', object_name: 'dbo.Orders', permission_name: 'INSERT', state: 'GRANT' },
        },
        {
          principal: { id: 'p-alice', server_id: 'srv-1', database_id: '', name: 'alice', principal_type: 'SQL_LOGIN', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{}' },
          permission: { id: 'tp-2', server_id: 'srv-1', database_id: 'db-1', principal_id: 'p-alice', scope_type: 'OBJECT', object_name: 'dbo.Orders', permission_name: 'UPDATE', state: 'GRANT' },
        },
        {
          principal: { id: 'p-role-ro', server_id: 'srv-1', database_id: 'db-1', name: 'db_datareader', principal_type: 'DATABASE_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{}' },
          permission: { id: 'tp-3', server_id: 'srv-1', database_id: 'db-1', principal_id: 'p-role-ro', scope_type: 'DATABASE', object_name: 'CoreERP', permission_name: 'SELECT', state: 'GRANT' },
        },
      ],
    })

    setApiOverride(createMockApi({ listPrincipals, queryPrincipalAccess, queryTargetAccess }))

    const wrapper = mount(ExplorerView)
    await flushPromises()
    await wrapper.find('[data-testid="explorer-mode-permissions"]').trigger('click')
    await flushPromises()

    // Kind filter separates Accounts vs Roles cleanly
    await wrapper.find('[data-testid="lens-kind-roles"]').trigger('click')
    expect(wrapper.find('[data-testid="principal-option-p-role-ro"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="principal-option-p-alice"]').exists()).toBe(false)

    await wrapper.find('[data-testid="lens-kind-accounts"]').trigger('click')
    expect(wrapper.find('[data-testid="principal-option-p-alice"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="principal-option-p-role-ro"]').exists()).toBe(false)

    // Clicking alice renders grouped permission categories + db_datareader meaning
    await wrapper.find('[data-testid="principal-option-p-alice"]').trigger('click')
    await flushPromises()
    const card = wrapper.find('[data-testid="permission-results-card"]')
    expect(card.find('[data-testid="perm-group-write"]').exists()).toBe(true)
    expect(card.find('[data-testid="perm-group-read"]').exists()).toBe(true)
    expect(card.text()).toContain('Escritura de datos')
    expect(card.text()).toContain('Solo lectura')
    expect(card.text()).toContain('db_datareader')

    // Toggle to detailed table view and back
    await card.find('[data-testid="permission-view-table"]').trigger('click')
    expect(card.find('[data-testid="perm-group-write"]').exists()).toBe(false)
    await card.find('[data-testid="permission-view-grouped"]').trigger('click')
    expect(card.find('[data-testid="perm-group-write"]').exists()).toBe(true)

    // Target access groups by category and consolidates alice's INSERT+UPDATE
    await wrapper.find('[data-testid="lens-tab-target"]').trigger('click')
    await wrapper.find('[data-testid="query-target-access-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="target-perm-group-write"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="target-perm-group-read"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="target-perm-group-write"]').text()).toContain('GRANT INSERT')
    expect(wrapper.find('[data-testid="target-perm-group-write"]').text()).toContain('GRANT UPDATE')
  })
})
