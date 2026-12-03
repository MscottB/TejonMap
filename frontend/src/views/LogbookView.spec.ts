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
})
