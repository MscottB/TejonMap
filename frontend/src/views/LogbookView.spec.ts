import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, KeepAlive, ref } from 'vue'
import LogbookView from './LogbookView.vue'
import { resetI18nForTests, setLocale } from '../i18n'
import { useAppStore } from '../stores/app'
import { useServersStore } from '../stores/servers'
import {
  resetApiOverride,
  setApiOverride,
  type AnnotationRecord,
  type AskAIResult,
  type CatalogDependencyRecord,
  type DatabaseCatalogView,
  type DatabaseRecord,
  type LogbookOverview,
  type LogbookSearchHit,
  type LogbookSearchRequest,
  type LogbookSearchResult,
  type SavedQueryRecord,
  type ServerView,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function makeServer(id = 'srv-1', name = 'Prod SQL 01'): ServerView {
  return {
    id,
    name,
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
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    last_audit_status: 'green',
    last_audit_json: '',
    last_scanned_at: '2026-12-01T00:00:00Z',
    database_count: 1,
    scanning: false,
  }
}

function makeDatabase(id = 'db-1', serverId = 'srv-1', name = 'CoreERP'): DatabaseRecord {
  return {
    id,
    server_id: serverId,
    name,
    state: 'ONLINE',
    accessible: true,
    owner: 'sa',
    collation: 'SQL_Latin1_General_CP1_CI_AS',
    size_mb: 500,
    metadata_json: '{}',
    last_seen_at: '2026-12-01T00:00:00Z',
  }
}

function makeCatalog(db = makeDatabase()): DatabaseCatalogView {
  return {
    database: db,
    objects: [
      {
        id: 'obj-orders',
        database_id: db.id,
        schema_name: 'dbo',
        name: 'Orders',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 100,
        description: '',
        is_encrypted: false,
        metadata_json: '{}',
        content_hash: 'h1',
        last_seen_at: '2026-12-01T00:00:00Z',
      },
    ],
    routines: [],
  }
}

function makeSavedQuery(): SavedQueryRecord {
  return {
    id: 'sq-1',
    server_id: 'srv-1',
    database_id: 'db-1',
    database_name: 'CoreERP',
    title: 'Ventas diarias',
    description: 'Resumen de facturación',
    sql_text: 'SELECT TOP 10 * FROM dbo.Orders;',
    group_name: 'Facturación',
    tags: ['diario'],
    is_favorite: true,
    related_routine_id: '',
    recommended_account: 'tejon_ro',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-02T00:00:00Z',
  }
}

function makeOverview(
  server = makeServer(),
  db = makeDatabase(),
  savedQueries: SavedQueryRecord[] = []
): LogbookOverview {
  return {
    databases: [
      {
        server_id: server.id,
        server_name: server.name,
        server_engine: server.engine,
        database_id: db.id,
        database_name: db.name,
        canonical_key: `${server.id}/${db.name}`,
        human_note: '',
        has_ai_draft: false,
        marker: '',
        object_count: 3,
        routine_count: 1,
        documented_objects: 1,
        documented_columns: 0,
        documented_routines: 0,
        saved_query_count: savedQueries.length,
        outgoing_dep_count: 0,
        incoming_dep_count: 0,
        updated_at: '2026-12-03T00:00:00Z',
      },
    ],
    active_database: {
      server_id: server.id,
      server_name: server.name,
      server_engine: server.engine,
      database_id: db.id,
      database_name: db.name,
      canonical_key: `${server.id}/${db.name}`,
      human_note: '',
      ai_drafts: [],
      marker: '',
      total_objects: 3,
      total_routines: 1,
      documented_object_count: 1,
      documented_column_count: 0,
      documented_routine_count: 0,
      undocumented_object_count: 2,
      undocumented_routine_count: 1,
      documented_objects: [
        {
          object_id: 'obj-orders',
          canonical_key: `${server.id}/${db.name}/dbo.Orders`,
          schema_name: 'dbo',
          object_name: 'Orders',
          object_type: 'table',
          title: 'dbo.Orders',
          self_documented: true,
          human_note: 'Pedidos de clientes',
          ai_drafts: [],
          has_ai_draft: false,
          native_description: '',
          marker: '',
          updated_at: '',
          outgoing_deps: [],
          incoming_deps: [],
          annotated_columns: [],
        },
      ],
      documented_routines: [],
      database_dependencies: [],
      incoming_dependencies: [],
      saved_queries: savedQueries,
    },
  }
}

function makeObjectHit(overrides: Partial<LogbookSearchHit> = {}): LogbookSearchHit {
  return {
    kind: 'object',
    canonical_key: 'srv-1/CoreERP/dbo.Orders',
    title: 'dbo.Orders',
    breadcrumb: 'Prod SQL 01 / CoreERP / dbo.Orders',
    server_id: 'srv-1',
    server_name: 'Prod SQL 01',
    database_id: 'db-1',
    database_name: 'CoreERP',
    object_id: 'obj-orders',
    schema_name: 'dbo',
    object_name: 'Orders',
    column_name: '',
    routine_id: '',
    routine_type: '',
    saved_query_id: '',
    data_type: '',
    doc_status: 'documented',
    has_human_note: true,
    has_ai_draft: false,
    human_note_preview: 'Pedidos y facturas',
    native_description: '',
    marker: '',
    outgoing_dep_count: 0,
    incoming_dep_count: 0,
    updated_at: '2026-12-03T00:00:00Z',
    matched_fields: ['human_note'],
    snippet_field: 'human_note',
    snippet_segments: [
      { text: 'Pedidos y ', match: false },
      { text: 'facturas', match: true },
    ],
    score: 8,
    ...overrides,
  }
}

function makeSearchResult(items: LogbookSearchHit[] = [], query = ''): LogbookSearchResult {
  return {
    query,
    total: items.length,
    has_more: false,
    relaxed_match: false,
    took_ms: 2,
    items,
    facets: {
      by_kind: items.reduce<Record<string, number>>((acc, item) => {
        acc[item.kind] = (acc[item.kind] ?? 0) + 1
        return acc
      }, {}),
      by_marker: {},
      documented_count: items.filter((i) => i.doc_status === 'documented').length,
      undocumented_count: items.filter((i) => i.doc_status === 'undocumented').length,
      schemas: ['dbo'],
    },
  }
}

describe('LogbookView', () => {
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

  it('saves server and database descriptions and refreshes store note maps', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const annotations: AnnotationRecord[] = []

    const base = createFallbackMockApi()
    const upsertAnnotation = vi.fn(async (req: { target_kind: string; target_key: string; notes: string; source: string }) => {
      const rec: AnnotationRecord = {
        id: `ann-${req.target_kind}`,
        target_kind: req.target_kind,
        target_key: req.target_key,
        notes: req.notes,
        source: req.source,
        revision: 1,
        updated_at: '2026-12-03T00:00:00Z',
      }
      annotations.push(rec)
      return rec
    })
    const getLogbookOverview = vi.fn(async () => makeOverview(server, db))

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => [...annotations]),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview,
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      getAIConfig: vi.fn(async () => ({
        enabled: true,
        provider_id: 'openai',
        base_url: 'https://api.openai.com/v1',
        model: 'gpt-4o-mini',
        has_api_key: true,
      })),
      upsertAnnotation,
    } as TejonApi)

    const serversStore = useServersStore()
    const wrapper = mount(LogbookView)
    await flushPromises()

    // Initial Inspector selection defaults to ActiveDatabase (srv-1/CoreERP)
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP')

    // Switch to Catalog Tree to select srv-1 explicitly
    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-node-server-srv-1"]').trigger('click')
    await flushPromises()

    const descInput = wrapper.get('[data-testid="logbook-desc-input"]')
    await descInput.setValue('Servidor principal ERP')
    await wrapper.get('[data-testid="logbook-save-desc-btn"]').trigger('click')
    await flushPromises()

    expect(upsertAnnotation).toHaveBeenCalledWith({
      target_kind: 'server',
      target_key: 'srv-1',
      notes: 'Servidor principal ERP',
      source: 'human',
    })
    expect(serversStore.serverNotes['srv-1']).toBe('Servidor principal ERP')

    await wrapper.get('[data-testid="logbook-node-database-db-1"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-desc-input"]').setValue('Base financiera')
    await wrapper.get('[data-testid="logbook-save-desc-btn"]').trigger('click')
    await flushPromises()

    expect(upsertAnnotation).toHaveBeenCalledWith({
      target_kind: 'database',
      target_key: 'srv-1/CoreERP',
      notes: 'Base financiera',
      source: 'human',
    })
    expect(serversStore.databaseNotes['srv-1/CoreERP']).toBe('Base financiera')
  })

  it('accepts or discards AI draft annotations', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const drafts: AnnotationRecord[] = [
      {
        id: 'draft-keep',
        target_kind: 'server',
        target_key: 'srv-1',
        notes: 'Borrador util de nodo',
        source: 'ai_draft',
        revision: 1,
        updated_at: '2026-12-03T00:00:00Z',
      },
      {
        id: 'draft-drop',
        target_kind: 'server',
        target_key: 'srv-1',
        notes: 'Borrador descartable',
        source: 'ai_draft',
        revision: 1,
        updated_at: '2026-12-03T00:00:00Z',
      },
    ]

    const base = createFallbackMockApi()
    const upsertAnnotation = vi.fn(async (req: { target_kind: string; target_key: string; notes: string; source: string }) => ({
      id: 'human-1',
      target_kind: req.target_kind,
      target_key: req.target_key,
      notes: req.notes,
      source: 'human',
      revision: 1,
      updated_at: '2026-12-03T00:00:00Z',
    }))
    const deleteAnnotation = vi.fn(async () => {})

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => [...drafts]),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      upsertAnnotation,
      deleteAnnotation,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-node-server-srv-1"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="accept-draft-btn-draft-keep"]').trigger('click')
    await flushPromises()
    expect(upsertAnnotation).toHaveBeenCalledWith(
      expect.objectContaining({
        target_kind: 'server',
        target_key: 'srv-1',
        notes: 'Borrador util de nodo',
        source: 'human',
      })
    )
    expect(deleteAnnotation).toHaveBeenCalledWith('draft-keep')

    await wrapper.get('[data-testid="discard-draft-btn-draft-drop"]').trigger('click')
    await flushPromises()
    expect(deleteAnnotation).toHaveBeenCalledWith('draft-drop')
  })

  it('adds a declared dependency and deletes it via confirmation dialog', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const depRecord: CatalogDependencyRecord = {
      id: 'dep-1',
      source_kind: 'database',
      source_key: 'srv-1/CoreERP',
      target_kind: 'external',
      target_key: 'SII_Factura',
      notes: 'Envío de DTE nocturno',
      source: 'human',
      updated_at: '2026-12-03T00:00:00Z',
    }
    const base = createFallbackMockApi()
    const upsertCatalogDependency = vi.fn(async () => depRecord)
    const deleteCatalogDependency = vi.fn(async () => {})

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      upsertCatalogDependency,
      deleteCatalogDependency,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-node-database-db-1"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="dep-mode-external"]').setValue(true)
    await wrapper.get('[data-testid="dep-external-input"]').setValue('SII_Factura')
    await wrapper.get('[data-testid="dep-notes-input"]').setValue('Envío de DTE nocturno')
    await wrapper.get('[data-testid="logbook-dep-form"]').trigger('submit')
    await flushPromises()

    expect(upsertCatalogDependency).toHaveBeenCalledWith({
      source_kind: 'database',
      source_key: 'srv-1/CoreERP',
      target_kind: 'external',
      target_key: 'SII_Factura',
      notes: 'Envío de DTE nocturno',
    })

    await wrapper.get('[data-testid="dep-delete-btn-dep-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logbook-delete-dep-modal"]').exists()).toBe(true)

    await wrapper.get('[data-testid="confirm-delete-dep-btn"]').trigger('click')
    await flushPromises()
    expect(deleteCatalogDependency).toHaveBeenCalledWith('dep-1')
    expect(wrapper.find('[data-testid="dep-delete-btn-dep-1"]').exists()).toBe(false)
  })

  it('preserves unsaved description drafts across catalogVersion reloads, mode switches, and inspector tab switches', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const base = createFallbackMockApi()

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => [
        {
          id: 'ann-1',
          target_kind: 'database',
          target_key: 'srv-1/CoreERP',
          notes: 'Nota guardada original',
          source: 'human',
          revision: 1,
          updated_at: '2026-12-03T00:00:00Z',
        },
      ]),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
    } as TejonApi)

    const serversStore = useServersStore()
    const wrapper = mount(LogbookView)
    await flushPromises()

    const textarea = wrapper.get<HTMLTextAreaElement>('[data-testid="logbook-desc-input"]')
    expect(textarea.element.value).toBe('Nota guardada original')

    await textarea.setValue('Borrador local sin guardar')

    // Switch across modes
    await wrapper.get('[data-testid="logbook-mode-search"]').trigger('click')
    await flushPromises()
    expect(textarea.element.value).toBe('Borrador local sin guardar')

    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()
    expect(textarea.element.value).toBe('Borrador local sin guardar')

    // Switch Inspector tabs (edit -> ask -> edit)
    await wrapper.get('[data-testid="inspector-tab-ask"]').trigger('click')
    await wrapper.get('[data-testid="inspector-tab-edit"]').trigger('click')
    expect(textarea.element.value).toBe('Borrador local sin guardar')

    // Catalog version reload
    serversStore.bumpCatalogVersion()
    await flushPromises()
    expect(textarea.element.value).toBe('Borrador local sin guardar')
  })

  it('renders AskAI answers as plain text without HTML injection and opens SQL without auto-executing', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog(db)
    const base = createFallbackMockApi()
    const executeReadOnlyQuery = vi.fn()
    const askResult: AskAIResult = {
      answer: 'Explicación segura <img src=x onerror=alert(1)>\n\n```sql\nSELECT TOP 10 * FROM dbo.Orders;\n```',
      used: [{ kind: 'object', id: 'obj-orders', label: 'SRV-1 / CoreERP / dbo.Orders' }],
      target_host: 'api.openai.com',
      privacy_summary: {
        row_data_included: false,
        secrets_redacted: true,
        hosts_anonymized: true,
      },
      truncated: false,
    }

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      getAIConfig: vi.fn(async () => ({
        enabled: true,
        provider_id: 'openai',
        base_url: 'https://api.openai.com/v1',
        model: 'gpt-4o-mini',
        has_api_key: true,
      })),
      askAIAboutCatalog: vi.fn(async () => askResult),
      executeReadOnlyQuery,
    } as TejonApi)

    const appStore = useAppStore()
    const openNewQuerySpy = vi.spyOn(appStore, 'openNewQueryDraft')

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="inspector-tab-ask"]').trigger('click')
    await wrapper.get('[data-testid="ask-ai-input"]').setValue('¿Cómo consulto pedidos?')
    await wrapper.get('[data-testid="ask-ai-submit-btn"]').trigger('click')
    await flushPromises()

    const answerBox = wrapper.get('[data-testid="ask-ai-answer"]')
    expect(answerBox.find('img').exists()).toBe(false)
    expect(answerBox.text()).toContain('<img src=x onerror=alert(1)>')

    const openBtn = answerBox.get('[data-testid^="ask-ai-open-query-btn-"]')
    await openBtn.trigger('click')

    expect(openNewQuerySpy).toHaveBeenCalledWith(
      expect.objectContaining({
        serverId: 'srv-1',
        sqlText: 'SELECT TOP 10 * FROM dbo.Orders;',
      })
    )
    expect(executeReadOnlyQuery).not.toHaveBeenCalled()
  })

  it('preserves paid in-flight AskAI response when question input is edited mid-request (D23)', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const base = createFallbackMockApi()

    let resolvePending!: (value: AskAIResult) => void
    const askAIAboutCatalog = vi.fn(
      () =>
        new Promise<AskAIResult>((resolve) => {
          resolvePending = resolve
        })
    )

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      getAIConfig: vi.fn(async () => ({
        enabled: true,
        provider_id: 'openai',
        base_url: 'https://api.openai.com/v1',
        model: 'gpt-4o-mini',
        has_api_key: true,
      })),
      askAIAboutCatalog,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="inspector-tab-ask"]').trigger('click')
    const input = wrapper.get('[data-testid="ask-ai-input"]')
    const submitBtn = wrapper.get<HTMLButtonElement>('[data-testid="ask-ai-submit-btn"]')

    await input.setValue('Primera pregunta')
    await submitBtn.trigger('click')
    expect(submitBtn.element.disabled).toBe(true)

    await input.setValue('Segunda pregunta editada')
    await flushPromises()
    expect(submitBtn.element.disabled).toBe(true)

    resolvePending({
      answer: 'Respuesta pagada preservada',
      used: [],
      target_host: 'api.openai.com',
      privacy_summary: {
        row_data_included: false,
        secrets_redacted: true,
        hosts_anonymized: true,
      },
      truncated: false,
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="ask-ai-answer"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="ask-ai-answer"]').text()).toContain('Respuesta pagada preservada')
    expect(wrapper.find('[data-testid="ask-ai-edited-hint"]').exists()).toBe(true)
  })

  it('auto-expands DB on click to list SPs, supports routine annotations/dependencies, and filters tree via unified search bar marker', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat: DatabaseCatalogView = {
      ...makeCatalog(db),
      routines: [
        {
          id: 'rt-1',
          database_id: 'db-1',
          schema_name: 'dbo',
          name: 'usp_CloseShift',
          routine_type: 'procedure',
          signature: '(@ShiftId INT)',
          description: '',
          definition: 'CREATE PROCEDURE dbo.usp_CloseShift AS SELECT 1;',
          is_encrypted: false,
          content_hash: 'rh1',
          last_seen_at: '2026-12-03T00:00:00Z',
        },
      ],
    }

    const base = createFallbackMockApi()
    const upsertAnnotation = vi.fn(async (req: { target_kind: string; target_key: string; notes: string; source: string }) => ({
      id: `ann-${req.target_kind}`,
      target_kind: req.target_kind,
      target_key: req.target_key,
      notes: req.notes,
      source: req.source,
      revision: 1,
      updated_at: '2026-12-03T00:00:00Z',
    }))
    const upsertCatalogBookmark = vi.fn(async (rec) => ({
      ...rec,
      id: rec.id || 'bm-rt-1',
      created_at: rec.created_at || '2026-12-03T00:00:00Z',
      updated_at: '2026-12-03T00:00:00Z',
    }))

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      listCatalogBookmarks: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      upsertAnnotation,
      upsertCatalogBookmark,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()

    // Clicking the database row selects it without auto-expanding; the chevron expands objects and SPs.
    await wrapper.get('[data-testid="logbook-node-database-db-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logbook-node-object-obj-orders"]').exists()).toBe(false)
    await wrapper.get('[data-testid="logbook-toggle-db-db-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logbook-node-object-obj-orders"]').exists()).toBe(true)
    const routineBtn = wrapper.get('[data-testid="logbook-node-routine-rt-1"]')

    await routineBtn.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('CREATE PROCEDURE dbo.usp_CloseShift')

    await wrapper.get('[data-testid="logbook-desc-input"]').setValue('Cierra turno de caja diario')
    await wrapper.get('[data-testid="logbook-save-desc-btn"]').trigger('click')
    await flushPromises()
    expect(upsertAnnotation).toHaveBeenCalledWith({
      target_kind: 'routine',
      target_key: 'srv-1/CoreERP/dbo.usp_CloseShift',
      notes: 'Cierra turno de caja diario',
      source: 'human',
    })

    // Mark routine as critical via 1-click marker tier pill and filter tree via unified search bar.
    await wrapper.get('[data-testid="marker-tier-critical"]').trigger('click')
    await flushPromises()
    expect(upsertCatalogBookmark).toHaveBeenCalledWith(
      expect.objectContaining({
        target_kind: 'routine',
        target_id: 'rt-1',
        tags: ['marker:critical'],
        is_favorite: true,
      })
    )

    await wrapper.get('[data-testid="logbook-filter-marker"]').setValue('critical')
    await flushPromises()
    expect(wrapper.find('[data-testid="logbook-node-routine-rt-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logbook-node-object-obj-orders"]').exists()).toBe(false)
  })

  it('shows column data types, PK, and technical metadata in tree, table card, and column detail panel', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog(db)
    const base = createFallbackMockApi()

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      getObjectDetail: vi.fn(async () => ({
        object: cat.objects[0]!,
        database: db,
        server,
        columns: [
          {
            id: 'col-1',
            object_id: 'obj-orders',
            ordinal_pos: 1,
            name: 'OrderId',
            data_type: 'int',
            is_nullable: false,
            is_pk: true,
            default_expr: '',
            description: '',
            check_or_enum_values: '',
          },
          {
            id: 'col-2',
            object_id: 'obj-orders',
            ordinal_pos: 2,
            name: 'Cliente',
            data_type: 'nvarchar(120)',
            is_nullable: true,
            is_pk: false,
            default_expr: "N''",
            description: 'Nombre comercial',
            check_or_enum_values: 'LEN(Cliente) > 0',
          },
        ],
        foreign_keys: [],
        annotations: [],
      })),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      listCatalogBookmarks: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()

    await wrapper.get('[data-testid="logbook-toggle-db-db-1"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-node-object-obj-orders"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="logbook-col-type-col-1"]').text()).toBe('int')
    expect(wrapper.get('[data-testid="logbook-col-type-col-2"]').text()).toBe('nvarchar(120)')

    const tableCols = wrapper.get('[data-testid="logbook-object-columns"]')
    expect(tableCols.text()).toContain('PK')
    expect(tableCols.text()).toContain('int')
    expect(tableCols.text()).toContain('nvarchar(120)')

    await wrapper.get('[data-testid="logbook-object-columns-item-Cliente"]').trigger('click')
    await flushPromises()

    const metaCard = wrapper.get('[data-testid="logbook-column-meta"]')
    expect(metaCard.text()).toContain('nvarchar(120)')
    expect(metaCard.text()).toContain('NULL')
    expect(metaCard.text()).toContain("N''")
    expect(metaCard.text()).toContain('LEN(Cliente) > 0')
    expect(metaCard.text()).toContain('Nombre comercial')
  })

  it('enforces enterprise_policy enforce_host_redaction, disable_adhoc_queries, and disable_remote_ai in LogbookAskAIPanel', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const base = createFallbackMockApi()
    const askAIAboutCatalog = vi.fn(async () => ({
      answer: 'Sugerencia:\n\n```sql\nSELECT TOP 5 * FROM dbo.Orders;\n```',
      used: [],
      target_host: 'localhost:11434',
      privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: true },
      truncated: false,
    }))
    const getAIConfig = vi
      .fn()
      .mockResolvedValueOnce({
        enabled: true,
        provider_id: 'openai',
        base_url: 'https://api.openai.com/v1',
        model: 'gpt-4o-mini',
        has_api_key: true,
      })
      .mockResolvedValue({
        enabled: true,
        provider_id: 'ollama',
        base_url: 'http://localhost:11434/v1',
        model: 'llama3.1',
        has_api_key: false,
      })

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      getAIConfig,
      askAIAboutCatalog,
    } as TejonApi)

    const appStore = useAppStore()
    const openNewQuerySpy = vi.spyOn(appStore, 'openNewQueryDraft')
    appStore.status = {
      ...appStore.status,
      enterprise_policy: {
        active: true,
        source: 'registry',
        organization_name: 'Acme Corp',
        block_amber_override: false,
        disable_adhoc_queries: true,
        require_ticket_for_amber: false,
        require_tls_strict: false,
        disable_remote_ai: true,
        enforce_host_redaction: true,
      },
    }

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="inspector-tab-ask"]').trigger('click')

    // 1. enforce_host_redaction locks ask-ai-redact-checkbox checked & disabled + shows banner
    expect(wrapper.find('[data-testid="ask-ai-redaction-policy-banner"]').exists()).toBe(true)
    const redactCheckbox = wrapper.get('[data-testid="ask-ai-redact-checkbox"]').element as HTMLInputElement
    expect(redactCheckbox.checked).toBe(true)
    expect(redactCheckbox.disabled).toBe(true)

    // 2. disable_adhoc_queries shows policy banner
    expect(wrapper.find('[data-testid="ask-ai-adhoc-policy-banner"]').exists()).toBe(true)

    // 3. disable_remote_ai blocks remote AI endpoint with banner & disabled submit
    expect(wrapper.find('[data-testid="ask-ai-remote-policy-banner"]').exists()).toBe(true)
    await wrapper.get('[data-testid="ask-ai-input"]').setValue('¿Qué tablas hay?')
    expect((wrapper.get('[data-testid="ask-ai-submit-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    await wrapper.get('[data-testid="ask-ai-submit-btn"]').trigger('click')
    expect(askAIAboutCatalog).not.toHaveBeenCalled()

    // Switching AI Settings to local loopback Ollama refreshes config and allows Ask AI
    appStore.showAISettingsModal = true
    await flushPromises()
    appStore.showAISettingsModal = false
    await flushPromises()

    expect(wrapper.find('[data-testid="ask-ai-remote-policy-banner"]').exists()).toBe(false)
    expect((wrapper.get('[data-testid="ask-ai-submit-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    await wrapper.get('[data-testid="ask-ai-submit-btn"]').trigger('click')
    await flushPromises()

    expect(askAIAboutCatalog).toHaveBeenCalledWith(expect.objectContaining({ redact_hosts: true }))

    // Even when AI returns a SQL snippet, "Abrir como consulta RO" is disabled under disable_adhoc_queries
    const openQueryBtn = wrapper.get('[data-testid^="ask-ai-open-query-btn-"]')
    expect((openQueryBtn.element as HTMLButtonElement).disabled).toBe(true)
    await openQueryBtn.trigger('click')
    expect(openNewQuerySpy).not.toHaveBeenCalled()
  })

  it('starts in overview with ActiveDatabase selected (falling back to servers[0]), keeps overview on server/DB changes, and auto-switches to search on query or Only documented toggle', async () => {
    vi.useFakeTimers()
    const srv1 = makeServer('srv-1', 'Prod SQL 01')
    const srv2 = makeServer('srv-2', 'BI Warehouse')
    const db1 = makeDatabase('db-1', 'srv-1', 'CoreERP')
    const db2 = makeDatabase('db-2', 'srv-2', 'Analytics')
    const base = createFallbackMockApi()

    const getLogbookOverview = vi.fn(async (serverId: string, databaseId: string): Promise<LogbookOverview> => {
      const ov1 = makeOverview(srv1, db1)
      const ov2 = makeOverview(srv2, db2)
      const allDbs = [...ov1.databases, ...ov2.databases]
      const chosen =
        (databaseId && allDbs.find((d) => d.database_id === databaseId)) ||
        (serverId && allDbs.find((d) => d.server_id === serverId)) ||
        allDbs[0]!
      const detail = chosen.database_id === 'db-2' ? ov2.active_database : ov1.active_database
      return { databases: allDbs, active_database: detail }
    })
    const searchLogbook = vi.fn(async (req: LogbookSearchRequest) =>
      makeSearchResult([makeObjectHit()], req.query ?? '')
    )

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [srv1, srv2]),
      listServerDatabases: vi.fn(async (srvId: string) => (srvId === 'srv-2' ? [db2] : [db1])),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview,
      searchLogbook,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    expect(wrapper.get('[data-testid="logbook-mode-overview"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.find('[data-testid="overview-active-database-sheet"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP')

    // Changing Servidor / BD in LogbookSearchBar stays in Resumen por BD
    await wrapper.get('[data-testid="logbook-filter-server"]').setValue('srv-2')
    await flushPromises()
    expect(wrapper.get('[data-testid="logbook-mode-overview"]').attributes('aria-selected')).toBe('true')
    expect(getLogbookOverview).toHaveBeenLastCalledWith('srv-2', '')
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-2/Analytics')

    await wrapper.get('[data-testid="logbook-filter-database"]').setValue('db-2')
    await flushPromises()
    expect(wrapper.get('[data-testid="logbook-mode-overview"]').attributes('aria-selected')).toBe('true')
    expect(getLogbookOverview).toHaveBeenLastCalledWith('srv-2', 'db-2')
    expect(searchLogbook).not.toHaveBeenCalled()

    // Typing search query auto-switches after debounce
    const searchInput = wrapper.get('[data-testid="logbook-global-search-input"]')
    await searchInput.setValue('facturas')
    expect(searchLogbook).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(250)
    await flushPromises()
    expect(wrapper.get('[data-testid="logbook-mode-search"]').attributes('aria-selected')).toBe('true')
    expect(searchLogbook).toHaveBeenLastCalledWith(expect.objectContaining({ query: 'facturas' }))

    // Enter executes immediately from overview
    await wrapper.get('[data-testid="logbook-clear-filters-btn"]').trigger('click')
    await wrapper.get('[data-testid="logbook-mode-overview"]').trigger('click')
    await flushPromises()
    searchLogbook.mockClear()

    await searchInput.setValue('orders')
    await searchInput.trigger('keydown.enter')
    await flushPromises()
    expect(wrapper.get('[data-testid="logbook-mode-search"]').attributes('aria-selected')).toBe('true')
    expect(searchLogbook).toHaveBeenCalledWith(expect.objectContaining({ query: 'orders' }))

    // Toggling "Solo documentados" auto-switches from overview to search with doc_status='documented'
    await wrapper.get('[data-testid="logbook-clear-filters-btn"]').trigger('click')
    await wrapper.get('[data-testid="logbook-mode-overview"]').trigger('click')
    await flushPromises()
    searchLogbook.mockClear()

    await wrapper.get('[data-testid="logbook-only-documented-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logbook-mode-search"]').attributes('aria-selected')).toBe('true')
    expect(searchLogbook).toHaveBeenLastCalledWith(expect.objectContaining({ doc_status: 'documented' }))

    // Un-toggling resets doc_status back to 'all'
    await wrapper.get('[data-testid="logbook-only-documented-btn"]').trigger('click')
    await flushPromises()
    expect(searchLogbook).toHaveBeenLastCalledWith(expect.objectContaining({ doc_status: 'all' }))
    wrapper.unmount()

    // Fallback to servers[0] when workspace has 0 scanned DBs
    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [srv1]),
      listServerDatabases: vi.fn(async () => []),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => ({ databases: [], active_database: null })),
      searchLogbook,
    } as TejonApi)
    const emptyDbWrapper = mount(LogbookView)
    await flushPromises()
    expect(emptyDbWrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('Prod SQL 01')
    emptyDbWrapper.unmount()
  })

  it('jumps from View N undocumented to search, opens saved_query read-only, and expands tree on Ver en árbol', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog(db)
    const sq = makeSavedQuery()
    const base = createFallbackMockApi()

    const undocHit = makeObjectHit({
      doc_status: 'undocumented',
      has_human_note: false,
      human_note_preview: '',
      snippet_field: '',
      snippet_segments: [],
    })
    const colHit: LogbookSearchHit = {
      ...makeObjectHit(),
      kind: 'column',
      canonical_key: 'srv-1/CoreERP/dbo.Orders.OrderId',
      title: 'dbo.Orders.OrderId',
      breadcrumb: 'Prod SQL 01 / CoreERP / dbo.Orders.OrderId',
      column_name: 'OrderId',
      data_type: 'int',
    }
    const searchLogbook = vi.fn(async (req: LogbookSearchRequest) => {
      if (req.doc_status === 'undocumented') {
        return makeSearchResult([undocHit, colHit], req.query ?? '')
      }
      return makeSearchResult([makeObjectHit()], req.query ?? '')
    })

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      getObjectDetail: vi.fn(async () => ({
        object: cat.objects[0]!,
        database: db,
        server,
        columns: [
          {
            id: 'col-1',
            object_id: 'obj-orders',
            ordinal_pos: 1,
            name: 'OrderId',
            data_type: 'int',
            is_nullable: false,
            is_pk: true,
            default_expr: '',
            description: '',
            check_or_enum_values: '',
          },
        ],
        foreign_keys: [],
        annotations: [],
      })),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      listSavedQueries: vi.fn(async () => [sq]),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db, [sq])),
      searchLogbook,
    } as TejonApi)

    const appStore = useAppStore()
    const openSavedSpy = vi.spyOn(appStore, 'openSavedQueryById')

    const wrapper = mount(LogbookView)
    await flushPromises()

    // Click saved query in overview -> opens read-only card in Inspector
    await wrapper.get('[data-testid="overview-saved-query-sq-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="inspector-saved-query-card"]').exists()).toBe(true)
    await wrapper.get('[data-testid="inspector-open-saved-query-btn"]').trigger('click')
    expect(openSavedSpy).toHaveBeenCalledWith('sq-1')

    // Click "Ver N sin documentar" -> jumps to Search with doc_status='undocumented' and kinds=['object', 'routine']
    await wrapper.get('[data-testid="overview-view-undocumented-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logbook-mode-search"]').attributes('aria-selected')).toBe('true')
    expect(searchLogbook).toHaveBeenCalledWith(
      expect.objectContaining({
        database_id: 'db-1',
        kinds: ['object', 'routine'],
        doc_status: 'undocumented',
      })
    )

    // Click "Ver en árbol" on column hit -> expands server/DB/object/column and switches to tree
    await wrapper.get('[data-testid="search-hit-open-tree-btn-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="logbook-mode-tree"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.find('[data-testid="logbook-node-object-obj-orders"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logbook-node-column-col-1"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP/dbo.Orders.OrderId')
  })

  it('focuses search bar on / and Ctrl+K outside editable fields, ignores / in desc textarea, and cleans up keydown listener', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const base = createFallbackMockApi()

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
    } as TejonApi)

    const removeSpy = vi.spyOn(window, 'removeEventListener')
    const wrapper = mount(LogbookView, { attachTo: document.body })
    await flushPromises()

    const searchInput = wrapper.get<HTMLInputElement>('[data-testid="logbook-global-search-input"]')
    const descInput = wrapper.get<HTMLTextAreaElement>('[data-testid="logbook-desc-input"]')

    // '/' focuses search when outside inputs
    ;(document.body as HTMLElement).focus?.()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true }))
    expect(document.activeElement).toBe(searchInput.element)

    // '/' is ignored while typing in logbook-desc-input
    descInput.element.focus()
    expect(document.activeElement).toBe(descInput.element)
    await descInput.trigger('keydown', { key: '/' })
    window.dispatchEvent(new KeyboardEvent('keydown', { key: '/', bubbles: true }))
    expect(document.activeElement).toBe(descInput.element)

    // Ctrl+K focuses search bar
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true }))
    expect(document.activeElement).toBe(searchInput.element)

    // Unmount cleans up keydown listener
    wrapper.unmount()
    expect(removeSpy).toHaveBeenCalledWith('keydown', expect.any(Function))
  })

  it('refreshes overview and active search after saving description or dependency while keeping descDraft clean and selection intact', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog(db)
    const annotations: AnnotationRecord[] = []
    const base = createFallbackMockApi()

    const getLogbookOverview = vi.fn(async () => makeOverview(server, db))
    const searchLogbook = vi.fn(async () => makeSearchResult([makeObjectHit()]))
    const upsertAnnotation = vi.fn(async (req: { target_kind: string; target_key: string; notes: string; source: string }) => {
      const rec: AnnotationRecord = {
        id: 'ann-obj',
        target_kind: req.target_kind,
        target_key: req.target_key,
        notes: req.notes,
        source: req.source,
        revision: 1,
        updated_at: '2026-12-03T00:00:00Z',
      }
      annotations.splice(0, annotations.length, rec)
      return rec
    })
    const upsertCatalogDependency = vi.fn(async () => ({
      id: 'dep-obj',
      source_kind: 'object',
      source_key: 'srv-1/CoreERP/dbo.Orders',
      target_kind: 'external',
      target_key: 'ERP_Billing',
      notes: 'Sincroniza facturas',
      source: 'human',
      updated_at: '2026-12-03T00:00:00Z',
    }))

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      getObjectDetail: vi.fn(async () => ({
        object: cat.objects[0]!,
        database: db,
        server,
        columns: [],
        foreign_keys: [],
        annotations: [],
      })),
      listAnnotations: vi.fn(async () => [...annotations]),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview,
      searchLogbook,
      upsertAnnotation,
      upsertCatalogDependency,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    // Select object from overview
    await wrapper.get('[data-testid="overview-select-object-obj-orders"]').trigger('click')
    await flushPromises()
    const overviewCallsBeforeSave = getLogbookOverview.mock.calls.length

    const descInput = wrapper.get<HTMLTextAreaElement>('[data-testid="logbook-desc-input"]')
    await descInput.setValue('  Tabla de órdenes principales  ')
    await wrapper.get('[data-testid="logbook-save-desc-btn"]').trigger('click')
    await flushPromises()

    expect(getLogbookOverview.mock.calls.length).toBeGreaterThan(overviewCallsBeforeSave)
    expect(descInput.element.value).toBe('Tabla de órdenes principales')
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP/dbo.Orders')

    // Switch to Search mode and add dependency -> refreshes both searchLogbook and overview
    await wrapper.get('[data-testid="logbook-mode-search"]').trigger('click')
    await flushPromises()
    const searchCallsBeforeDep = searchLogbook.mock.calls.length
    const overviewCallsBeforeDep = getLogbookOverview.mock.calls.length

    await wrapper.get('[data-testid="dep-mode-external"]').setValue(true)
    await wrapper.get('[data-testid="dep-external-input"]').setValue('ERP_Billing')
    await wrapper.get('[data-testid="logbook-dep-form"]').trigger('submit')
    await flushPromises()

    expect(searchLogbook.mock.calls.length).toBeGreaterThan(searchCallsBeforeDep)
    expect(getLogbookOverview.mock.calls.length).toBeGreaterThan(overviewCallsBeforeDep)
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP/dbo.Orders')
  })

  it('applies pendingLogbookTarget for column selection and clears the store intent', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog(db)
    const base = createFallbackMockApi()

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      getObjectDetail: vi.fn(async () => ({
        object: cat.objects[0]!,
        database: db,
        server,
        columns: [
          {
            id: 'col-1',
            object_id: 'obj-orders',
            ordinal_pos: 1,
            name: 'OrderId',
            data_type: 'int',
            is_nullable: false,
            is_pk: true,
            default_expr: '',
            description: 'PK pedido',
            check_or_enum_values: '',
          },
        ],
        foreign_keys: [],
        annotations: [],
      })),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
    } as TejonApi)

    const appStore = useAppStore()
    appStore.openInLogbook({
      kind: 'column',
      serverId: 'srv-1',
      databaseId: 'db-1',
      objectId: 'obj-orders',
      columnName: 'OrderId',
    })

    const wrapper = mount(LogbookView)
    await flushPromises()

    expect(appStore.pendingLogbookTarget).toBeNull()
    expect(wrapper.find('[data-testid="logbook-column-meta"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP/dbo.Orders.OrderId')
  })

  it('resets stale filters on View N undocumented, shows removable multi-kind chip, and avoids double searchLogbook calls', async () => {
    const srv1 = makeServer('srv-1', 'Prod SQL 01')
    const srv2 = makeServer('srv-2', 'BI Warehouse')
    const db1 = makeDatabase('db-1', 'srv-1', 'CoreERP')
    const db2 = makeDatabase('db-2', 'srv-2', 'Analytics')
    const base = createFallbackMockApi()

    const searchLogbook = vi.fn(async (req: LogbookSearchRequest) =>
      makeSearchResult([makeObjectHit({ doc_status: 'undocumented', has_human_note: false })], req.query ?? '')
    )

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [srv1, srv2]),
      listServerDatabases: vi.fn(async (srvId: string) => (srvId === 'srv-2' ? [db2] : [db1])),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => ({
        databases: [...makeOverview(srv1, db1).databases, ...makeOverview(srv2, db2).databases],
        active_database: makeOverview(srv1, db1).active_database,
      })),
      searchLogbook,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    // Seed active text query + stale filters across multiple fields
    await wrapper.get('[data-testid="logbook-global-search-input"]').setValue('obsoleto')
    await wrapper.get('[data-testid="logbook-global-search-input"]').trigger('keydown.enter')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-filter-marker"]').setValue('critical')
    await wrapper.get('[data-testid="logbook-more-filters-btn"]').trigger('click')
    await wrapper.get('[data-testid="logbook-filter-data-type"]').setValue('varchar')
    await wrapper.get('[data-testid="logbook-filter-has-deps"]').setValue(true)
    await wrapper.get('[data-testid="logbook-filter-match-in"]').setValue('definition')
    await flushPromises()

    await wrapper.get('[data-testid="logbook-mode-overview"]').trigger('click')
    await flushPromises()
    searchLogbook.mockClear()

    // Click "Ver N sin documentar" -> must reset residual filters and show multi-kind chip
    await wrapper.get('[data-testid="overview-view-undocumented-btn"]').trigger('click')
    await flushPromises()

    expect(searchLogbook).toHaveBeenCalledTimes(1)
    expect(searchLogbook).toHaveBeenCalledWith(
      expect.objectContaining({
        query: '',
        database_id: 'db-1',
        kinds: ['object', 'routine'],
        doc_status: 'undocumented',
        marker: 'all',
        has_dependencies: false,
        schema_name: '',
        data_type: '',
        match_in: [],
      })
    )
    expect(wrapper.get<HTMLInputElement>('[data-testid="logbook-global-search-input"]').element.value).toBe('')
    expect(wrapper.get('[data-testid="active-filter-chip-kind"]').text()).toContain('Tablas y vistas, SPs y rutinas')

    // Dismissing multi-kind chip clears kinds with 1 searchLogbook call
    searchLogbook.mockClear()
    await wrapper.get('[data-testid="remove-filter-chip-kind"]').trigger('click')
    await flushPromises()
    expect(searchLogbook).toHaveBeenCalledTimes(1)
    expect(searchLogbook).toHaveBeenLastCalledWith(expect.objectContaining({ kinds: [] }))
    expect(wrapper.find('[data-testid="active-filter-chip-kind"]').exists()).toBe(false)

    // Toggling Only documented while docStatus='undocumented' and clearing docStatus chip each trigger 1 search call
    await wrapper.get('[data-testid="logbook-filter-doc-status"]').setValue('undocumented')
    await flushPromises()
    searchLogbook.mockClear()
    await wrapper.get('[data-testid="logbook-only-documented-btn"]').trigger('click')
    await flushPromises()
    expect(searchLogbook).toHaveBeenCalledTimes(1)
    expect(searchLogbook).toHaveBeenLastCalledWith(expect.objectContaining({ doc_status: 'documented' }))

    searchLogbook.mockClear()
    await wrapper.get('[data-testid="remove-filter-chip-docStatus"]').trigger('click')
    await flushPromises()
    expect(searchLogbook).toHaveBeenCalledTimes(1)
    expect(searchLogbook).toHaveBeenLastCalledWith(expect.objectContaining({ doc_status: 'all' }))
  })

  it('waits for KeepAlive reactivation reload after catalogVersion bump before resolving pendingLogbookTarget', async () => {
    const server = makeServer()
    const db = makeDatabase()
    let currentCat = makeCatalog(db)
    let columnsByObject: Record<string, Array<{
      id: string; object_id: string; ordinal_pos: number; name: string; data_type: string;
      is_nullable: boolean; is_pk: boolean; default_expr: string; description: string; check_or_enum_values: string
    }>> = { 'obj-orders': [] }

    const base = createFallbackMockApi()
    const listServers = vi.fn(async () => [server])
    const listServerDatabases = vi.fn(async () => [db])
    setApiOverride({
      ...base,
      listServers,
      listServerDatabases,
      listDatabaseCatalog: vi.fn(async () => currentCat),
      getObjectDetail: vi.fn(async (objId: string) => ({
        object: currentCat.objects.find((o) => o.id === objId) ?? currentCat.objects[0]!,
        database: db,
        server,
        columns: columnsByObject[objId] ?? [],
        foreign_keys: [],
        annotations: [],
      })),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
    } as TejonApi)

    const active = ref(true)
    const Host = defineComponent({
      setup() {
        return () => h(KeepAlive, null, active.value ? [h(LogbookView)] : [])
      },
    })

    const wrapper = mount(Host)
    await flushPromises()
    expect(listServers).toHaveBeenCalledTimes(1)
    expect(listServerDatabases).toHaveBeenCalledTimes(1)

    // Deactivate LogbookView via KeepAlive
    active.value = false
    await flushPromises()

    // Simulate a scan adding dbo.Invoices while LogbookView is inactive
    currentCat = {
      database: db,
      objects: [
        ...currentCat.objects,
        {
          id: 'obj-invoices',
          database_id: db.id,
          schema_name: 'dbo',
          name: 'Invoices',
          object_type: 'table',
          parent_object_id: '',
          row_estimate: 42,
          description: '',
          is_encrypted: false,
          metadata_json: '{}',
          content_hash: 'h2',
          last_seen_at: '2026-12-04T00:00:00Z',
        },
      ],
      routines: [],
    }
    columnsByObject = {
      ...columnsByObject,
      'obj-invoices': [
        {
          id: 'col-inv-total',
          object_id: 'obj-invoices',
          ordinal_pos: 1,
          name: 'InvoiceTotal',
          data_type: 'decimal(12,2)',
          is_nullable: false,
          is_pk: false,
          default_expr: '',
          description: 'Total factura',
          check_or_enum_values: '',
        },
      ],
    }

    const serversStore = useServersStore()
    const appStore = useAppStore()
    serversStore.bumpCatalogVersion()
    appStore.openInLogbook({
      kind: 'column',
      serverId: 'srv-1',
      databaseId: 'db-1',
      objectId: 'obj-invoices',
      columnName: 'InvoiceTotal',
    })
    await flushPromises()

    // Target must stay pending until KeepAlive reactivates and finishes fresh catalog reload
    expect(appStore.pendingLogbookTarget).not.toBeNull()

    active.value = true
    await flushPromises()

    expect(appStore.pendingLogbookTarget).toBeNull()
    expect(wrapper.find('[data-testid="logbook-column-meta"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP/dbo.Invoices.InvoiceTotal')
    wrapper.unmount()
  })

  it('syncs filters.databaseId on DB card click and View in DB, preserves unsaved descDraft on active card click, and clears deleted server/DB filters', async () => {
    const srv1 = makeServer('srv-1', 'Prod SQL 01')
    const srv2 = makeServer('srv-2', 'BI Warehouse')
    const db1 = makeDatabase('db-1', 'srv-1', 'CoreERP')
    const db2 = makeDatabase('db-2', 'srv-2', 'Analytics')
    const base = createFallbackMockApi()

    let currentServers = [srv1, srv2]
    let currentDbsBySrv: Record<string, DatabaseRecord[]> = { 'srv-1': [db1], 'srv-2': [db2] }

    const getLogbookOverview = vi.fn(async (serverId: string, databaseId: string): Promise<LogbookOverview> => {
      const ov1 = makeOverview(srv1, db1)
      const ov2 = makeOverview(srv2, db2)
      const allDbs = [
        ...(currentDbsBySrv['srv-1'] ? ov1.databases : []),
        ...(currentDbsBySrv['srv-2'] ? ov2.databases : []),
      ]
      const chosen =
        (databaseId && allDbs.find((d) => d.database_id === databaseId)) ||
        (serverId && allDbs.find((d) => d.server_id === serverId)) ||
        allDbs[0]
      const detail = chosen
        ? chosen.database_id === 'db-2'
          ? ov2.active_database
          : ov1.active_database
        : null
      return { databases: allDbs, active_database: detail }
    })

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [...currentServers]),
      listServerDatabases: vi.fn(async (srvId: string) => currentDbsBySrv[srvId] ?? []),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview,
      searchLogbook: vi.fn(async () =>
        makeSearchResult([
          makeObjectHit({
            canonical_key: 'srv-2/Analytics/dbo.Sales',
            title: 'dbo.Sales',
            breadcrumb: 'BI Warehouse / Analytics / dbo.Sales',
            server_id: 'srv-2',
            server_name: 'BI Warehouse',
            database_id: 'db-2',
            database_name: 'Analytics',
            object_id: 'obj-sales',
            object_name: 'Sales',
          }),
        ])
      ),
    } as TejonApi)

    const serversStore = useServersStore()
    const wrapper = mount(LogbookView)
    await flushPromises()

    // Filter to db-1 in search bar, then click db-2 card -> filters.databaseId stays synced
    await wrapper.get('[data-testid="logbook-filter-database"]').setValue('db-1')
    await flushPromises()
    await wrapper.get('[data-testid="overview-db-card-db-2"]').trigger('click')
    await flushPromises()

    expect(wrapper.get<HTMLSelectElement>('[data-testid="logbook-filter-database"]').element.value).toBe('db-2')
    expect(wrapper.get('[data-testid="active-filter-chip-database"]').text()).toContain('Analytics')

    // Type unsaved draft on active DB card (db-2) and re-click db-2 card -> draft preserved without reload
    const descInput = wrapper.get<HTMLTextAreaElement>('[data-testid="logbook-desc-input"]')
    await descInput.setValue('Borrador activo sin guardar')
    const callsBeforeActiveClick = getLogbookOverview.mock.calls.length
    await wrapper.get('[data-testid="overview-db-card-db-2"]').trigger('click')
    await flushPromises()
    expect(descInput.element.value).toBe('Borrador activo sin guardar')
    expect(getLogbookOverview.mock.calls.length).toBe(callsBeforeActiveClick)

    // Clicking another DB card (db-1) while dirty also preserves descDraft
    await wrapper.get('[data-testid="overview-db-card-db-1"]').trigger('click')
    await flushPromises()
    expect(descInput.element.value).toBe('Borrador activo sin guardar')

    // Save/reset draft cleanly, filter to srv-1 + db-1, select srv-2/db-2 hit in Search, click "Ver en BD"
    await descInput.setValue('')
    await wrapper.get('[data-testid="logbook-filter-server"]').setValue('srv-1')
    await wrapper.get('[data-testid="logbook-filter-database"]').setValue('db-1')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-mode-search"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="search-hit-card-0"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="inspector-view-in-db-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="logbook-mode-overview"]').attributes('aria-selected')).toBe('true')
    expect(wrapper.get<HTMLSelectElement>('[data-testid="logbook-filter-server"]').element.value).toBe('')
    expect(wrapper.get<HTMLSelectElement>('[data-testid="logbook-filter-database"]').element.value).toBe('db-2')

    // Deleting filtered server srv-2 and bumping catalogVersion clears stale serverId/databaseId
    await wrapper.get('[data-testid="logbook-filter-server"]').setValue('srv-2')
    await wrapper.get('[data-testid="logbook-filter-database"]').setValue('db-2')
    await flushPromises()

    currentServers = [srv1]
    currentDbsBySrv = { 'srv-1': [db1] }
    serversStore.bumpCatalogVersion()
    await flushPromises()

    expect(wrapper.get<HTMLSelectElement>('[data-testid="logbook-filter-server"]').element.value).toBe('')
    expect(wrapper.get<HTMLSelectElement>('[data-testid="logbook-filter-database"]').element.value).toBe('')
  })

  it('ignores stale loadAll overview response when superseded by a newer loadOverview request', async () => {
    const srv1 = makeServer('srv-1', 'Prod SQL 01')
    const srv2 = makeServer('srv-2', 'BI Warehouse')
    const db1 = makeDatabase('db-1', 'srv-1', 'CoreERP')
    const db2 = makeDatabase('db-2', 'srv-2', 'Analytics')
    const ov1 = makeOverview(srv1, db1)
    const ov2 = makeOverview(srv2, db2)
    const combinedDbs = [...ov1.databases, ...ov2.databases]
    const base = createFallbackMockApi()

    let resolveSlowLoadAllOv!: (val: LogbookOverview) => void
    let callIndex = 0
    const getLogbookOverview = vi.fn((_serverId: string, databaseId: string): Promise<LogbookOverview> => {
      callIndex += 1
      if (callIndex === 2) {
        return new Promise<LogbookOverview>((resolve) => {
          resolveSlowLoadAllOv = resolve
        })
      }
      const detail = databaseId === 'db-2' ? ov2.active_database : ov1.active_database
      return Promise.resolve({ databases: combinedDbs, active_database: detail })
    })

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [srv1, srv2]),
      listServerDatabases: vi.fn(async (srvId: string) => (srvId === 'srv-2' ? [db2] : [db1])),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview,
      searchLogbook: vi.fn(async () => makeSearchResult([])),
    } as TejonApi)

    const serversStore = useServersStore()
    const wrapper = mount(LogbookView)
    await flushPromises()
    expect(wrapper.get('[data-testid="overview-active-database-sheet"]').text()).toContain('CoreERP')

    // Trigger catalogVersion reload (call #2 slow loadAll overview)
    serversStore.bumpCatalogVersion()
    await Promise.resolve()

    // While slow loadAll overview is still in flight, click db-2 card -> call #3 resolves immediately
    await wrapper.get('[data-testid="overview-db-card-db-2"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="overview-active-database-sheet"]').text()).toContain('Analytics')

    // Now resolve stale call #2 with db-1 -> must NOT overwrite db-2!
    resolveSlowLoadAllOv({ databases: combinedDbs, active_database: ov1.active_database })
    await flushPromises()
    expect(wrapper.get('[data-testid="overview-active-database-sheet"]').text()).toContain('Analytics')
  })

  it('aligns the left mode tablist inside logbook-left-pane symmetrically with the right inspector pane', async () => {
    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      listServers: vi.fn(async () => []),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async (): Promise<LogbookOverview> => ({ databases: [], active_database: null })),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    const leftPane = wrapper.get('[data-testid="logbook-left-pane"]')
    const rightPane = wrapper.get('[data-testid="logbook-right-pane"]')
    expect(leftPane.find('[data-testid="logbook-mode-overview"]').exists()).toBe(true)
    expect(rightPane.find('[data-testid="inspector-tab-edit"]').exists()).toBe(true)
    expect(leftPane.classes()).toContain('lg:h-full')
    expect(rightPane.classes()).toContain('lg:h-full')
  })

  it('labels a database with its application in the tree and documents a table and its columns without leaving it', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog(db)
    const makeColumn = (id: string, name: string) => ({
      id,
      object_id: 'obj-orders',
      ordinal_pos: 1,
      name,
      data_type: 'int',
      is_nullable: false,
      is_pk: false,
      default_expr: '',
      description: '',
      check_or_enum_values: '',
    })
    const base = createFallbackMockApi()
    const upsertAnnotation = vi.fn(async (req: { target_kind: string; target_key: string; notes: string; source: string }) => ({
      id: `ann-${req.target_key}`,
      target_kind: req.target_kind,
      target_key: req.target_key,
      notes: req.notes,
      source: req.source,
      revision: 1,
      updated_at: '2026-12-03T00:00:00Z',
    }))
    const upsertCatalogBookmark = vi.fn(async (rec) => ({ ...rec, id: rec.id || 'bm-db-1' }))

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      getObjectDetail: vi.fn(async () => ({
        object: cat.objects[0]!,
        database: db,
        server,
        columns: [makeColumn('col-1', 'OrderId'), makeColumn('col-2', 'Cliente')],
        foreign_keys: [],
        annotations: [],
      })),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      listCatalogBookmarks: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      upsertAnnotation,
      upsertCatalogBookmark,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()
    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-node-database-db-1"]').trigger('click')
    await flushPromises()

    // Application label typed in the inspector shows up next to the database in the tree.
    const labelInput = wrapper.get('[data-testid="logbook-app-label-input"]')
    await labelInput.setValue('Facturación')
    await labelInput.trigger('keydown', { key: 'Enter' })
    await flushPromises()
    expect(upsertCatalogBookmark).toHaveBeenCalledWith(
      expect.objectContaining({ target_kind: 'database', target_id: 'db-1', tags: ['app:Facturación'] })
    )
    expect(wrapper.get('[data-testid="logbook-node-database-db-1"]').text()).toContain('CoreERP (Facturación)')

    await wrapper.get('[data-testid="logbook-toggle-db-db-1"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-node-object-obj-orders"]').trigger('click')
    await flushPromises()

    // Table description: Ctrl+Enter saves and the confirmation sits next to the editor.
    const descInput = wrapper.get('[data-testid="logbook-desc-input"]')
    await descInput.setValue('Pedidos de clientes')
    expect(wrapper.find('[data-testid="logbook-desc-dirty"]').exists()).toBe(true)
    await descInput.trigger('keydown', { key: 'Enter', ctrlKey: true })
    await flushPromises()
    expect(upsertAnnotation).toHaveBeenCalledWith({
      target_kind: 'object',
      target_key: 'srv-1/CoreERP/dbo.Orders',
      notes: 'Pedidos de clientes',
      source: 'human',
    })
    expect(wrapper.find('[data-testid="logbook-desc-saved"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="logbook-desc-dirty"]').exists()).toBe(false)

    // Column descriptions: two columns in a row, the table stays selected.
    await wrapper.get('[data-testid="logbook-describe-columns-btn"]').trigger('click')
    for (const [name, note] of [['OrderId', 'Identificador del pedido'], ['Cliente', 'Nombre comercial']] as const) {
      const input = wrapper.get(`[data-testid="logbook-colnote-input-${name}"]`)
      await input.setValue(note)
      await input.trigger('blur')
      await flushPromises()
      expect(upsertAnnotation).toHaveBeenLastCalledWith({
        target_kind: 'column',
        target_key: `srv-1/CoreERP/dbo.Orders.${name}`,
        notes: note,
        source: 'human',
      })
      expect(wrapper.find(`[data-testid="logbook-colnote-saved-${name}"]`).exists()).toBe(true)
    }
    expect(upsertAnnotation).toHaveBeenCalledTimes(3)
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP/dbo.Orders')
    expect(wrapper.find('[data-testid="logbook-column-meta"]').exists()).toBe(false)
  })

  it('shows 1-click legacy app: migration banner and displays linked application badges in Overview and Tree', async () => {
    const migrateBookmarkAppLabelsToApplications = vi.fn().mockResolvedValue({
      found_bookmarks: 1,
      created_apps: 1,
      linked_assets: 1,
      cleaned_bookmarks: 1,
      skipped_bookmarks: 0,
    })
    let migrated = false
    const listCatalogBookmarks = vi.fn(async () =>
      migrated
        ? []
        : [
            {
              id: 'bm-legacy',
              target_kind: 'database',
              target_id: 'db-1',
              server_id: 'srv-1',
              database_id: 'db-1',
              label: 'CoreERP',
              group_name: '',
              tags: ['app:Portal Legacy'],
              is_favorite: false,
              recommended_account: '',
              notes: '',
              created_at: '',
              updated_at: '',
            },
          ]
    )
    const listAllApplicationAssetLinks = vi.fn(async () => [
      {
        application_id: 'app-portal',
        application_name: 'Portal Legacy',
        criticality: 'critical',
        asset_kind: 'database',
        asset_key: 'srv-1/CoreERP',
        usage_role: 'uses',
        database_id: 'db-1',
      },
    ])

    const server = makeServer()
    const db = makeDatabase()
    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      listCatalogBookmarks,
      listApplications: vi.fn(async () => []),
      listAllApplicationAssetLinks,
      migrateBookmarkAppLabelsToApplications: vi.fn(async () => {
        migrated = true
        return migrateBookmarkAppLabelsToApplications()
      }),
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    // Overview card shows linked application badge
    expect(wrapper.find('[data-testid="overview-db-app-badge-db-1-app-portal"]').exists()).toBe(true)

    // Legacy migration banner appears and triggers migration in 1 click
    expect(wrapper.find('[data-testid="logbook-legacy-app-migrate-banner"]').exists()).toBe(true)
    await wrapper.get('[data-testid="logbook-legacy-app-migrate-btn"]').trigger('click')
    await flushPromises()

    expect(migrateBookmarkAppLabelsToApplications).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="logbook-legacy-app-migrate-banner"]').exists()).toBe(false)
  })

  it('F19 preserves custom bookmark label when toggling database status', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const upsertCatalogBookmark = vi.fn(async (rec) => ({
      ...rec,
      id: rec.id || 'bm-custom',
      created_at: rec.created_at || '2026-12-01T00:00:00Z',
      updated_at: '2026-12-03T00:00:00Z',
    }))
    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      listCatalogBookmarks: vi.fn(async () => [
        {
          id: 'bm-custom',
          target_kind: 'database',
          target_id: 'db-1',
          server_id: 'srv-1',
          database_id: 'db-1',
          label: 'Mi Alias Personalizado',
          group_name: 'ERP',
          tags: [],
          is_favorite: true,
          recommended_account: '',
          notes: '',
          created_at: '2026-12-01T00:00:00Z',
          updated_at: '2026-12-01T00:00:00Z',
        },
      ]),
      upsertCatalogBookmark,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="db-status-btn-active"]').trigger('click')
    await flushPromises()

    expect(upsertCatalogBookmark).toHaveBeenCalledWith(
      expect.objectContaining({
        target_kind: 'database',
        target_id: 'db-1',
        label: 'Mi Alias Personalizado',
      })
    )
  })

  it('F18 protects unsaved draft on same-item reclick, openInLogbook intent, and beforeunload', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog(db)
    const upsertAnnotation = vi.fn(async (req: { target_kind: string; target_key: string; notes: string; source: string }) => ({
      id: 'ann-saved',
      target_kind: req.target_kind,
      target_key: req.target_key,
      notes: req.notes,
      source: req.source,
      revision: 1,
      updated_at: '2026-12-03T00:00:00Z',
    }))
    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      listCatalogBookmarks: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      upsertAnnotation,
    } as TejonApi)

    const appStore = useAppStore()
    const wrapper = mount(LogbookView)
    await flushPromises()

    const descInput = wrapper.get<HTMLTextAreaElement>('[data-testid="logbook-desc-input"]')
    await descInput.setValue('Borrador sin guardar')

    // 1. Re-clicking the currently selected DB in tree mode must keep the draft and NOT open modal.
    await wrapper.get('[data-testid="logbook-mode-tree"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="logbook-node-database-db-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="logbook-unsaved-modal"]').exists()).toBe(false)
    expect(descInput.element.value).toBe('Borrador sin guardar')

    // 2. beforeunload cancels while dirty.
    const unloadEvt = new Event('beforeunload', { cancelable: true })
    window.dispatchEvent(unloadEvt)
    expect(unloadEvt.defaultPrevented).toBe(true)

    // 3. openInLogbook targeting a different node prompts unsaved modal; Cancel keeps draft.
    appStore.openInLogbook({ kind: 'object', serverId: 'srv-1', databaseId: 'db-1', objectId: 'obj-orders' })
    await flushPromises()
    expect(wrapper.find('[data-testid="logbook-unsaved-modal"]').exists()).toBe(true)
    await wrapper.get('[data-testid="logbook-unsaved-cancel-btn"]').trigger('click')
    await flushPromises()
    expect(descInput.element.value).toBe('Borrador sin guardar')
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('srv-1/CoreERP')

    // 4. Re-open intent and click Save & continue -> saves then navigates to dbo.Orders.
    appStore.openInLogbook({ kind: 'object', serverId: 'srv-1', databaseId: 'db-1', objectId: 'obj-orders' })
    await flushPromises()
    await wrapper.get('[data-testid="logbook-unsaved-save-btn"]').trigger('click')
    await flushPromises()
    expect(upsertAnnotation).toHaveBeenCalledWith(
      expect.objectContaining({ target_kind: 'database', notes: 'Borrador sin guardar' })
    )
    expect(wrapper.get('[data-testid="inspector-panel-edit"]').text()).toContain('dbo.Orders')

    wrapper.unmount()
  })

  it('G20 waits for in-flight save before switching workspace and prompts if save fails', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog(db)
    let rejectSave!: (err: Error) => void
    const upsertAnnotation = vi.fn(
      () => new Promise<never>((_resolve, reject) => {
        rejectSave = reject
      })
    )
    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listDatabaseCatalog: vi.fn(async () => cat),
      listAnnotations: vi.fn(async () => []),
      listCatalogDependencies: vi.fn(async () => []),
      listCatalogBookmarks: vi.fn(async () => []),
      getLogbookOverview: vi.fn(async () => makeOverview(server, db)),
      searchLogbook: vi.fn(async () => makeSearchResult([])),
      upsertAnnotation,
    } as TejonApi)

    const appStore = useAppStore()
    const wrapper = mount(LogbookView)
    await flushPromises()

    const descInput = wrapper.get<HTMLTextAreaElement>('[data-testid="logbook-desc-input"]')
    await descInput.setValue('Nota en vuelo')
    await wrapper.get('[data-testid="logbook-save-desc-btn"]').trigger('click')
    await flushPromises()

    const switchWorkspaceSpy = vi.fn()
    appStore.runWithUnsavedGuard(switchWorkspaceSpy)
    await flushPromises()

    // While saving, workspace switch must NOT run yet.
    expect(switchWorkspaceSpy).not.toHaveBeenCalled()

    // If the save rejects, Logbook must keep the draft and open the unsaved prompt instead of switching.
    rejectSave(new Error('disk error'))
    await flushPromises()
    await flushPromises()
    expect(switchWorkspaceSpy).not.toHaveBeenCalled()
    expect(wrapper.find('[data-testid="logbook-unsaved-modal"]').exists()).toBe(true)

    wrapper.unmount()
  })
})
