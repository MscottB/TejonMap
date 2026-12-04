import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import LogbookView from './LogbookView.vue'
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
  type ServerView,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function makeServer(): ServerView {
  return {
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

function makeDatabase(): DatabaseRecord {
  return {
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
  }
}

function makeCatalog(): DatabaseCatalogView {
  return {
    database: makeDatabase(),
    objects: [
      {
        id: 'obj-orders',
        database_id: 'db-1',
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

describe('LogbookView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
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

    setApiOverride({
      ...base,
      listServers: vi.fn(async () => [server]),
      listServerDatabases: vi.fn(async () => [db]),
      listAnnotations: vi.fn(async () => [...annotations]),
      listCatalogDependencies: vi.fn(async () => []),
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
      upsertAnnotation,
      deleteAnnotation,
    } as TejonApi)

    const wrapper = mount(LogbookView)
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
      upsertCatalogDependency,
      deleteCatalogDependency,
    } as TejonApi)

    const wrapper = mount(LogbookView)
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

  it('preserves unsaved description drafts across catalogVersion reloads', async () => {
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
          target_kind: 'server',
          target_key: 'srv-1',
          notes: 'Nota guardada original',
          source: 'human',
          revision: 1,
          updated_at: '2026-12-03T00:00:00Z',
        },
      ]),
      listCatalogDependencies: vi.fn(async () => []),
    } as TejonApi)

    const serversStore = useServersStore()
    const wrapper = mount(LogbookView)
    await flushPromises()

    const textarea = wrapper.get<HTMLTextAreaElement>('[data-testid="logbook-desc-input"]')
    expect(textarea.element.value).toBe('Nota guardada original')

    await textarea.setValue('Borrador local sin guardar')
    serversStore.bumpCatalogVersion()
    await flushPromises()

    expect(textarea.element.value).toBe('Borrador local sin guardar')
  })

  it('renders AskAI answers as plain text without HTML injection and opens SQL without auto-executing', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat = makeCatalog()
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

  it('invalidates stale AskAI responses when question input changes mid-request', async () => {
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

    const input = wrapper.get('[data-testid="ask-ai-input"]')
    const submitBtn = wrapper.get<HTMLButtonElement>('[data-testid="ask-ai-submit-btn"]')

    await input.setValue('Primera pregunta')
    await submitBtn.trigger('click')
    expect(submitBtn.element.disabled).toBe(true)

    await input.setValue('Segunda pregunta editada')
    await flushPromises()
    expect(submitBtn.element.disabled).toBe(false)

    resolvePending({
      answer: 'Respuesta vieja obsoleta',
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

    expect(wrapper.find('[data-testid="ask-ai-answer"]').exists()).toBe(false)
  })

  it('auto-expands DB on click to list SPs, supports routine annotations/dependencies, and filters by marker tier', async () => {
    const server = makeServer()
    const db = makeDatabase()
    const cat: DatabaseCatalogView = {
      ...makeCatalog(),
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
      upsertAnnotation,
      upsertCatalogBookmark,
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    // Clicking the database row auto-expands it and renders both objects and SPs.
    await wrapper.get('[data-testid="logbook-node-database-db-1"]').trigger('click')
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

    // Mark routine as critical via 1-click marker tier pill and filter tree by critical.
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
    const cat = makeCatalog()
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
    } as TejonApi)

    const wrapper = mount(LogbookView)
    await flushPromises()

    await wrapper.get('[data-testid="logbook-node-database-db-1"]').trigger('click')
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
})
