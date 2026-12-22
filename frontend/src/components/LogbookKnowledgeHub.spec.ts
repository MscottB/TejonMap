import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount, type DOMWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import LogbookDatabaseOverview from './LogbookDatabaseOverview.vue'
import LogbookInspectorPanel from './LogbookInspectorPanel.vue'
import LogbookSearchBar from './LogbookSearchBar.vue'
import LogbookSearchResults from './LogbookSearchResults.vue'
import LogbookTreePanel from './LogbookTreePanel.vue'
import { resetI18nForTests, setLocale } from '../i18n'
import { useAppStore } from '../stores/app'
import {
  resetApiOverride,
  setApiOverride,
  type AnnotationRecord,
  type CatalogBookmarkRecord,
  type CatalogDependencyRecord,
  type ColumnRecord,
  type DatabaseRecord,
  type LogbookOverview,
  type LogbookSearchHit,
  type LogbookSearchResult,
  type SavedQueryRecord,
  type ServerView,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'
import { buildSelectionFromSearchHit, buildServerNode, type LogbookNodeSelection } from '../utils/logbook'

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

function makeSavedQuery(): SavedQueryRecord {
  return {
    id: 'sq-1',
    server_id: 'srv-1',
    database_id: 'db-1',
    database_name: 'CoreERP',
    title: 'Ventas diarias',
    description: 'Consulta resumen de facturas emitidas',
    sql_text: 'SELECT TOP 50 * FROM dbo.Orders ORDER BY CreatedAt DESC;',
    group_name: 'Facturación',
    tags: ['diario', 'ventas'],
    is_favorite: true,
    related_routine_id: '',
    recommended_account: 'tejon_ro',
    created_at: '2026-12-01T00:00:00Z',
    updated_at: '2026-12-02T00:00:00Z',
  }
}

describe('Logbook Knowledge Hub components & helpers', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetI18nForTests()
    setLocale('es')
    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      getAIConfig: vi.fn(async () => ({
        enabled: true,
        provider_id: 'ollama',
        base_url: 'http://localhost:11434/v1',
        model: 'llama3.1',
        has_api_key: false,
      })),
    } as TejonApi)
  })

  afterEach(() => {
    resetApiOverride()
    resetI18nForTests()
    vi.restoreAllMocks()
  })

  describe('buildSelectionFromSearchHit', () => {
    it('maps catalog hits to LogbookNodeSelection and returns null for saved_query', () => {
      const sqHit: LogbookSearchHit = {
        kind: 'saved_query',
        canonical_key: 'saved_query|sq-1',
        title: 'Ventas diarias',
        breadcrumb: 'Prod SQL 01 / CoreERP / Ventas diarias',
        server_id: 'srv-1',
        server_name: 'Prod SQL 01',
        database_id: 'db-1',
        database_name: 'CoreERP',
        object_id: '',
        schema_name: '',
        object_name: '',
        column_name: '',
        routine_id: '',
        routine_type: '',
        saved_query_id: 'sq-1',
        data_type: '',
        doc_status: 'documented',
        has_human_note: false,
        has_ai_draft: false,
        human_note_preview: '',
        native_description: '',
        marker: '',
        outgoing_dep_count: 0,
        incoming_dep_count: 0,
        updated_at: '',
        matched_fields: [],
        snippet_field: '',
        snippet_segments: [],
        score: 1,
      }
      expect(buildSelectionFromSearchHit(sqHit)).toBeNull()

      const srvSel = buildSelectionFromSearchHit({
        ...sqHit,
        kind: 'server',
        canonical_key: 'srv-1',
        title: 'Prod SQL 01',
        breadcrumb: 'Prod SQL 01',
        database_id: '',
        database_name: '',
        saved_query_id: '',
      })
      expect(srvSel).toMatchObject({ kind: 'server', canonicalKey: 'srv-1', serverId: 'srv-1' })

      const dbSel = buildSelectionFromSearchHit({
        ...sqHit,
        kind: 'database',
        canonical_key: 'srv-1/CoreERP',
        title: 'CoreERP',
        breadcrumb: 'Prod SQL 01 / CoreERP',
        saved_query_id: '',
      })
      expect(dbSel).toMatchObject({ kind: 'database', canonicalKey: 'srv-1/CoreERP', databaseId: 'db-1' })

      const objSel = buildSelectionFromSearchHit(
        {
          ...sqHit,
          kind: 'object',
          canonical_key: 'srv-1/CoreERP/dbo.Orders',
          title: 'dbo.Orders',
          breadcrumb: 'Prod SQL 01 / CoreERP / dbo.Orders',
          object_id: 'obj-1',
          schema_name: 'dbo',
          object_name: 'Orders',
          saved_query_id: '',
        },
        [
          {
            id: 'fk-1',
            database_id: 'db-1',
            constraint_name: 'FK_Orders_Customers',
            src_object_id: 'obj-1',
            src_column: 'CustomerId',
            dst_object_id: 'obj-cust',
            dst_column: 'Id',
          },
        ]
      )
      expect(objSel).toMatchObject({ kind: 'object', objectId: 'obj-1' })
      expect(objSel?.foreignKeys).toHaveLength(1)

      const colHit: LogbookSearchHit = {
        ...sqHit,
        kind: 'column',
        canonical_key: 'srv-1/CoreERP/dbo.Orders.Total',
        title: 'dbo.Orders.Total',
        breadcrumb: 'Prod SQL 01 / CoreERP / dbo.Orders.Total',
        object_id: 'obj-1',
        schema_name: 'dbo',
        object_name: 'Orders',
        column_name: 'Total',
        saved_query_id: '',
        data_type: 'decimal(12,2)',
      }
      expect(buildSelectionFromSearchHit(colHit)).toEqual({
        kind: 'column',
        canonicalKey: 'srv-1/CoreERP/dbo.Orders.Total',
        label: 'Prod SQL 01 / CoreERP / dbo.Orders.Total',
        serverId: 'srv-1',
        serverName: 'Prod SQL 01',
        databaseId: 'db-1',
        databaseName: 'CoreERP',
        objectId: 'obj-1',
        schemaName: 'dbo',
        objectName: 'Orders',
        columnName: 'Total',
      })

      const rtHit: LogbookSearchHit = {
        ...sqHit,
        kind: 'routine',
        canonical_key: 'srv-1/CoreERP/dbo.usp_CloseShift',
        title: 'dbo.usp_CloseShift',
        breadcrumb: 'Prod SQL 01 / CoreERP / dbo.usp_CloseShift',
        schema_name: 'dbo',
        object_name: 'usp_CloseShift',
        routine_id: 'rt-1',
        routine_type: 'procedure',
        saved_query_id: '',
      }
      const rtSel = buildSelectionFromSearchHit(rtHit, undefined, {
        id: 'rt-1',
        database_id: 'db-1',
        schema_name: 'dbo',
        name: 'usp_CloseShift',
        routine_type: 'procedure',
        signature: '(@ShiftId INT)',
        description: '',
        definition: 'CREATE PROCEDURE dbo.usp_CloseShift AS SELECT 1;',
        is_encrypted: false,
        content_hash: 'h',
        last_seen_at: '',
      })
      expect(rtSel).toMatchObject({
        kind: 'routine',
        routineId: 'rt-1',
        routineSignature: '(@ShiftId INT)',
        routineDefinition: 'CREATE PROCEDURE dbo.usp_CloseShift AS SELECT 1;',
      })
    })
  })

  describe('LogbookTreePanel unified filter mode', () => {
    it('omits local filter controls when hideLocalFilters=true and filters via externalFilters', async () => {
      const srv1 = makeServer('srv-1', 'Alpha Server')
      const srv2 = makeServer('srv-2', 'Beta Server')
      const wrapper = mount(LogbookTreePanel, {
        props: {
          servers: [srv1, srv2],
          databasesByServer: {},
          catalogByDb: {},
          columnsByObj: {},
          annotations: [
            {
              id: 'ann-1',
              target_kind: 'server',
              target_key: 'srv-1',
              notes: 'Documentado',
              source: 'human',
              revision: 1,
              updated_at: '',
            },
          ],
          dependencies: [],
          bookmarks: [],
          expandedServers: {},
          expandedDbs: {},
          expandedObjs: {},
          loadingDbs: {},
          loadingObjs: {},
          selectedKey: '',
          loading: false,
          hideLocalFilters: true,
          externalFilters: {
            searchText: 'Beta',
            withoutDescOnly: true,
            withDepsOnly: false,
            markerFilter: 'all',
          },
        },
      })

      expect(wrapper.find('[data-testid="logbook-tree-search"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="logbook-filter-no-desc"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="logbook-filter-with-deps"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="logbook-filter-marker"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="logbook-node-server-srv-1"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="logbook-node-server-srv-2"]').exists()).toBe(true)
    })

    it('preserves standalone filter controls when hideLocalFilters is false or omitted', async () => {
      const srv1 = makeServer('srv-1', 'Alpha Server')
      const srv2 = makeServer('srv-2', 'Beta Server')
      const wrapper = mount(LogbookTreePanel, {
        props: {
          servers: [srv1, srv2],
          databasesByServer: {},
          catalogByDb: {},
          columnsByObj: {},
          annotations: [],
          dependencies: [],
          bookmarks: [],
          expandedServers: {},
          expandedDbs: {},
          expandedObjs: {},
          loadingDbs: {},
          loadingObjs: {},
          selectedKey: '',
          loading: false,
        },
      })

      await wrapper.get('[data-testid="logbook-tree-search"]').setValue('Alpha')
      expect(wrapper.find('[data-testid="logbook-node-server-srv-1"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="logbook-node-server-srv-2"]').exists()).toBe(false)
    })
  })

  describe('LogbookSearchResults', () => {
    it('renders safe <mark> segments without XSS HTML injection, relaxed banner, facets, open-in-tree, and pagination', async () => {
      const xssHit: LogbookSearchHit = {
        kind: 'object',
        canonical_key: 'srv-1/CoreERP/dbo.Orders',
        title: 'dbo.Orders',
        breadcrumb: 'Prod SQL 01 / CoreERP / dbo.Orders',
        server_id: 'srv-1',
        server_name: 'Prod SQL 01',
        database_id: 'db-1',
        database_name: 'CoreERP',
        object_id: 'obj-1',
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
        human_note_preview: 'Factura <img src=x onerror=alert(1)> principal',
        native_description: '',
        marker: 'critical',
        outgoing_dep_count: 2,
        incoming_dep_count: 1,
        updated_at: '2026-12-03T00:00:00Z',
        matched_fields: ['human_note'],
        snippet_field: 'human_note',
        snippet_segments: [
          { text: 'Tabla de ', match: false },
          { text: 'Factura', match: true },
          { text: ' <img src=x onerror=alert(1)>', match: false },
        ],
        score: 9.5,
      }

      const result: LogbookSearchResult = {
        query: 'factura extra',
        total: 65,
        has_more: true,
        relaxed_match: true,
        took_ms: 14,
        items: [xssHit],
        facets: {
          by_kind: { object: 40, column: 25 },
          by_marker: { critical: 1 },
          documented_count: 50,
          undocumented_count: 15,
          schemas: ['dbo'],
        },
      }

      const wrapper = mount(LogbookSearchResults, {
        props: {
          result,
          loading: false,
          activeKind: '',
          selectedKey: '',
          limit: 50,
          offset: 0,
        },
      })

      expect(wrapper.get('[data-testid="logbook-results-count"]').text()).toContain('65')
      expect(wrapper.get('[data-testid="logbook-results-count"]').text()).toContain('14')
      expect(wrapper.find('[data-testid="logbook-results-relaxed-banner"]').exists()).toBe(true)

      const snippetEl = wrapper.get('[data-testid="search-hit-snippet"]')
      expect(snippetEl.find('img').exists()).toBe(false)
      expect(snippetEl.text()).toContain('<img src=x onerror=alert(1)>')
      const marks = snippetEl.findAll('mark')
      expect(marks).toHaveLength(1)
      expect(marks[0]?.text()).toBe('Factura')

      await wrapper.get('[data-testid="search-facet-column"]').trigger('click')
      expect(wrapper.emitted('select-kind-facet')?.[0]).toEqual(['column'])

      await wrapper.get('[data-testid="search-hit-open-tree-btn-0"]').trigger('click')
      expect(wrapper.emitted('open-in-tree')?.[0]?.[0]).toMatchObject({ canonical_key: 'srv-1/CoreERP/dbo.Orders' })
      expect(wrapper.emitted('select-hit')).toBeUndefined()

      await wrapper.get('[data-testid="search-hit-card-0"]').trigger('click')
      expect(wrapper.emitted('select-hit')?.[0]?.[0]).toMatchObject({ canonical_key: 'srv-1/CoreERP/dbo.Orders' })

      expect(wrapper.text()).toContain('1–1 de 65')
      await wrapper.get('[data-testid="search-next-page-btn"]').trigger('click')
      expect(wrapper.emitted('page-change')?.[0]).toEqual([50])
    })

    it('hides open-in-tree on saved_query hits and renders empty state when total=0', () => {
      const sqResult: LogbookSearchResult = {
        query: 'ventas',
        total: 1,
        has_more: false,
        relaxed_match: false,
        took_ms: 3,
        items: [
          {
            kind: 'saved_query',
            canonical_key: 'saved_query|sq-1',
            title: 'Ventas diarias',
            breadcrumb: 'Prod SQL 01 / CoreERP / Ventas diarias',
            server_id: 'srv-1',
            server_name: 'Prod SQL 01',
            database_id: 'db-1',
            database_name: 'CoreERP',
            object_id: '',
            schema_name: '',
            object_name: '',
            column_name: '',
            routine_id: '',
            routine_type: '',
            saved_query_id: 'sq-1',
            data_type: '',
            doc_status: 'documented',
            has_human_note: false,
            has_ai_draft: false,
            human_note_preview: '',
            native_description: 'Consulta resumen',
            marker: '',
            outgoing_dep_count: 0,
            incoming_dep_count: 0,
            updated_at: '',
            matched_fields: ['name'],
            snippet_field: 'name',
            snippet_segments: [{ text: 'Ventas diarias', match: true }],
            score: 5,
          },
        ],
        facets: { by_kind: { saved_query: 1 }, by_marker: {}, documented_count: 1, undocumented_count: 0, schemas: [] },
      }
      const wrapper = mount(LogbookSearchResults, { props: { result: sqResult } })
      expect(wrapper.find('[data-testid="search-hit-open-tree-btn-0"]').exists()).toBe(false)

      const emptyWrapper = mount(LogbookSearchResults, {
        props: {
          result: {
            query: 'nada',
            total: 0,
            has_more: false,
            relaxed_match: false,
            took_ms: 1,
            items: [],
            facets: { by_kind: {}, by_marker: {}, documented_count: 0, undocumented_count: 0, schemas: [] },
          },
        },
      })
      expect(emptyWrapper.find('[data-testid="logbook-results-empty"]').exists()).toBe(true)
    })
  })

  describe('LogbookDatabaseOverview', () => {
    it('renders coverage bars, SelfDocumented=false badge with clickable AnnotatedColumns, and View Undocumented button', async () => {
      const overview: LogbookOverview = {
        databases: [
          {
            server_id: 'srv-1',
            server_name: 'Prod SQL 01',
            server_engine: 'mssql',
            database_id: 'db-1',
            database_name: 'CoreERP',
            canonical_key: 'srv-1/CoreERP',
            human_note: 'BD central de ventas',
            has_ai_draft: false,
            marker: 'critical',
            object_count: 10,
            routine_count: 5,
            documented_objects: 3,
            documented_columns: 2,
            documented_routines: 1,
            saved_query_count: 1,
            outgoing_dep_count: 1,
            incoming_dep_count: 1,
            updated_at: '2026-12-03T00:00:00Z',
          },
        ],
        active_database: {
          server_id: 'srv-1',
          server_name: 'Prod SQL 01',
          server_engine: 'mssql',
          database_id: 'db-1',
          database_name: 'CoreERP',
          canonical_key: 'srv-1/CoreERP',
          human_note: 'BD central de ventas',
          ai_drafts: [],
          marker: 'critical',
          total_objects: 10,
          total_routines: 5,
          documented_object_count: 3,
          documented_column_count: 2,
          documented_routine_count: 1,
          undocumented_object_count: 7,
          undocumented_routine_count: 4,
          documented_objects: [
            {
              object_id: 'obj-orders',
              canonical_key: 'srv-1/CoreERP/dbo.Orders',
              schema_name: 'dbo',
              object_name: 'Orders',
              object_type: 'table',
              title: 'dbo.Orders',
              self_documented: false,
              human_note: '',
              ai_drafts: [],
              has_ai_draft: false,
              native_description: '',
              marker: '',
              updated_at: '',
              outgoing_deps: [],
              incoming_deps: [],
              annotated_columns: [
                {
                  column_id: 'col-status',
                  canonical_key: 'srv-1/CoreERP/dbo.Orders.Status',
                  column_name: 'Status',
                  data_type: 'varchar(20)',
                  is_pk: false,
                  is_nullable: false,
                  default_expr: '',
                  check_or_enum_values: '',
                  human_note: 'Estado fiscal del pedido',
                  ai_drafts: [],
                  has_ai_draft: false,
                  native_description: '',
                  marker: 'important',
                  updated_at: '',
                  outgoing_deps: [],
                  incoming_deps: [],
                },
              ],
            },
          ],
          documented_routines: [],
          database_dependencies: [
            {
              id: 'dep-ext',
              source_kind: 'database',
              source_key: 'srv-1/CoreERP',
              source_label: 'Prod SQL 01 / CoreERP',
              target_kind: 'external',
              target_key: 'SII_DTE',
              target_label: 'SII_DTE',
              is_external: true,
              notes: 'Facturación electrónica',
              updated_at: '',
            },
          ],
          incoming_dependencies: [
            {
              id: 'dep-in',
              source_kind: 'database',
              source_key: 'srv-1/Reporting',
              source_label: 'Prod SQL 01 / Reporting',
              target_kind: 'database',
              target_key: 'srv-1/CoreERP',
              target_label: 'Prod SQL 01 / CoreERP',
              is_external: false,
              notes: 'Lee ventas consolidadas',
              updated_at: '',
            },
          ],
          saved_queries: [makeSavedQuery()],
        },
      }

      const wrapper = mount(LogbookDatabaseOverview, {
        props: {
          overview,
          serverId: 'srv-1',
          loading: false,
        },
      })

      expect(wrapper.get('[data-testid="overview-db-card-db-1"]').text()).toContain('4 de 15')
      expect(wrapper.find('[data-testid="overview-columns-only-badge-obj-orders"]').exists()).toBe(true)

      await wrapper.get('[data-testid="overview-col-btn-obj-orders-Status"]').trigger('click')
      expect(wrapper.emitted('select-column')?.[0]?.[0]).toMatchObject({ column_name: 'Status' })

      const undocBtn = wrapper.get('[data-testid="overview-view-undocumented-btn"]')
      expect(undocBtn.text()).toContain('11')
      await undocBtn.trigger('click')
      expect(wrapper.emitted('view-undocumented')?.[0]?.[0]).toEqual({
        databaseId: 'db-1',
        kinds: ['object', 'routine'],
        docStatus: 'undocumented',
      })

      await wrapper.get('[data-testid="overview-select-object-obj-orders"]').trigger('click')
      expect(wrapper.emitted('select-object')?.[0]?.[0]).toMatchObject({ object_id: 'obj-orders' })

      await wrapper.get('[data-testid="overview-saved-query-sq-1"]').trigger('click')
      expect(wrapper.emitted('select-saved-query')?.[0]?.[0]).toMatchObject({ id: 'sq-1' })

      await wrapper.get('[data-testid="overview-db-card-db-1"]').trigger('click')
      expect(wrapper.emitted('select-database')?.[0]).toEqual(['db-1'])
    })

    it('shows guided empty state CTAs when DocumentedObjects and DocumentedRoutines are empty', async () => {
      const emptyOverview: LogbookOverview = {
        databases: [
          {
            server_id: 'srv-1',
            server_name: 'Prod SQL 01',
            server_engine: 'mssql',
            database_id: 'db-1',
            database_name: 'CoreERP',
            canonical_key: 'srv-1/CoreERP',
            human_note: '',
            has_ai_draft: false,
            marker: '',
            object_count: 5,
            routine_count: 0,
            documented_objects: 0,
            documented_columns: 0,
            documented_routines: 0,
            saved_query_count: 0,
            outgoing_dep_count: 0,
            incoming_dep_count: 0,
            updated_at: '',
          },
        ],
        active_database: {
          server_id: 'srv-1',
          server_name: 'Prod SQL 01',
          server_engine: 'mssql',
          database_id: 'db-1',
          database_name: 'CoreERP',
          canonical_key: 'srv-1/CoreERP',
          human_note: '',
          ai_drafts: [],
          marker: '',
          total_objects: 5,
          total_routines: 0,
          documented_object_count: 0,
          documented_column_count: 0,
          documented_routine_count: 0,
          undocumented_object_count: 5,
          undocumented_routine_count: 0,
          documented_objects: [],
          documented_routines: [],
          database_dependencies: [],
          incoming_dependencies: [],
          saved_queries: [],
        },
      }

      const wrapper = mount(LogbookDatabaseOverview, {
        props: { overview: emptyOverview },
      })

      expect(wrapper.find('[data-testid="overview-empty-knowledge"]').exists()).toBe(true)
      await wrapper.get('[data-testid="overview-empty-document-db-btn"]').trigger('click')
      expect(wrapper.emitted('select-database-node')).toHaveLength(1)

      await wrapper.get('[data-testid="overview-empty-explore-tree-btn"]').trigger('click')
      expect(wrapper.emitted('explore-in-tree')?.[0]).toEqual(['db-1'])
    })

    it('guards stale active_database server mismatch, adds break-all on canonical_key, and renders external object incoming_deps as non-clickable', async () => {
      const overview: LogbookOverview = {
        databases: [
          {
            server_id: 'srv-1',
            server_name: 'Prod SQL 01',
            server_engine: 'mssql',
            database_id: 'db-1',
            database_name: 'CoreERP',
            canonical_key: 'srv-1/CoreERP',
            human_note: '',
            has_ai_draft: false,
            marker: '',
            object_count: 1,
            routine_count: 0,
            documented_objects: 1,
            documented_columns: 0,
            documented_routines: 0,
            saved_query_count: 0,
            outgoing_dep_count: 0,
            incoming_dep_count: 1,
            updated_at: '',
          },
          {
            server_id: 'srv-2',
            server_name: 'BI Warehouse',
            server_engine: 'postgres',
            database_id: 'db-2',
            database_name: 'Analytics',
            canonical_key: 'srv-2/Analytics',
            human_note: '',
            has_ai_draft: false,
            marker: '',
            object_count: 1,
            routine_count: 0,
            documented_objects: 1,
            documented_columns: 0,
            documented_routines: 0,
            saved_query_count: 0,
            outgoing_dep_count: 0,
            incoming_dep_count: 1,
            updated_at: '',
          },
        ],
        active_database: {
          server_id: 'srv-1',
          server_name: 'Prod SQL 01',
          server_engine: 'mssql',
          database_id: 'db-1',
          database_name: 'CoreERP',
          canonical_key: 'srv-1/CoreERP/very_long_canonical_key_example',
          human_note: '',
          ai_drafts: [],
          marker: '',
          total_objects: 1,
          total_routines: 0,
          documented_object_count: 1,
          documented_column_count: 0,
          documented_routine_count: 0,
          undocumented_object_count: 0,
          undocumented_routine_count: 0,
          documented_objects: [
            {
              object_id: 'obj-orders',
              canonical_key: 'srv-1/CoreERP/dbo.Orders',
              schema_name: 'dbo',
              object_name: 'Orders',
              object_type: 'table',
              title: 'dbo.Orders',
              self_documented: true,
              human_note: 'Pedidos',
              ai_drafts: [],
              has_ai_draft: false,
              native_description: '',
              marker: '',
              updated_at: '',
              outgoing_deps: [],
              incoming_deps: [
                {
                  id: 'dep-ext-in',
                  source_kind: 'external',
                  source_key: 'BillingCron',
                  source_label: 'BillingCron',
                  target_kind: 'object',
                  target_key: 'srv-1/CoreERP/dbo.Orders',
                  target_label: 'dbo.Orders',
                  is_external: false,
                  notes: '',
                  updated_at: '',
                },
                {
                  id: 'dep-cat-in',
                  source_kind: 'routine',
                  source_key: 'srv-1/CoreERP/dbo.usp_Sync',
                  source_label: 'dbo.usp_Sync',
                  target_kind: 'object',
                  target_key: 'srv-1/CoreERP/dbo.Orders',
                  target_label: 'dbo.Orders',
                  is_external: false,
                  notes: '',
                  updated_at: '',
                },
              ],
              annotated_columns: [],
            },
          ],
          documented_routines: [],
          database_dependencies: [],
          incoming_dependencies: [],
          saved_queries: [],
        },
      }

      // Mismatched serverId hides stale active_database sheet
      const mismatched = mount(LogbookDatabaseOverview, {
        props: { overview, serverId: 'srv-2' },
      })
      expect(mismatched.find('[data-testid="overview-active-database-sheet"]').exists()).toBe(false)

      // Matching serverId shows canonical_key with break-all and non-clickable external incoming_dep
      const matched = mount(LogbookDatabaseOverview, {
        props: { overview, serverId: 'srv-1' },
      })
      const sheet = matched.get('[data-testid="overview-active-database-sheet"]')
      expect(sheet.find('p.break-all').text()).toBe('srv-1/CoreERP/very_long_canonical_key_example')

      const objCard = matched.get('[data-testid="overview-object-card-obj-orders"]')
      const depButtons = objCard.findAll('button').filter((b) => b.text().includes('←'))
      expect(depButtons).toHaveLength(1)
      expect(depButtons[0]?.text()).toContain('dbo.usp_Sync')
      const extSpan = objCard.findAll('span').find((s) => s.text().includes('← BillingCron'))
      expect(extSpan).toBeDefined()
      await depButtons[0]?.trigger('click')
      expect(matched.emitted('navigate-key')?.[0]).toEqual([
        { kind: 'routine', key: 'srv-1/CoreERP/dbo.usp_Sync' },
      ])
    })
  })

  describe('LogbookInspectorPanel', () => {
    it('keeps LogbookAskAIPanel mounted via v-show across tab switches and navigates incoming deps', async () => {
      const srv = makeServer()
      const db = makeDatabase()
      const selected = buildServerNode(srv)
      const incomingDep: CatalogDependencyRecord = {
        id: 'dep-in-1',
        source_kind: 'database',
        source_key: 'srv-1/CoreERP',
        target_kind: 'server',
        target_key: 'SRV-1',
        notes: 'Depende del host primario',
        source: 'human',
        updated_at: '',
      }

      const wrapper = mount(LogbookInspectorPanel, {
        attachTo: document.body,
        props: {
          selected,
          selectedSavedQuery: null,
          servers: [srv],
          databasesByServer: { 'srv-1': [db] },
          annotations: [],
          dependencies: [incomingDep],
          bookmarks: [],
          descDraft: '',
          savingDesc: false,
          savingDep: false,
        },
      })
      try {
        await flushPromises()

        // Switch to Ask AI tab, type a question, switch back to Edit, then return to Ask AI
        await wrapper.get('[data-testid="inspector-tab-ask"]').trigger('click')
        const askPanel = wrapper.get('[data-testid="logbook-ask-ai-panel"]')
        expect(askPanel.isVisible()).toBe(true)
        const askInput = wrapper.get<HTMLTextAreaElement>('[data-testid="ask-ai-input"]')
        await askInput.setValue('Pregunta persistida en memoria DOM')

        await wrapper.get('[data-testid="inspector-tab-edit"]').trigger('click')
        expect(wrapper.find('[data-testid="logbook-ask-ai-panel"]').exists()).toBe(true)
        expect(askPanel.isVisible()).toBe(false)

        await wrapper.get('[data-testid="inspector-tab-ask"]').trigger('click')
        expect(askPanel.isVisible()).toBe(true)
        expect(askInput.element.value).toBe('Pregunta persistida en memoria DOM')

        await wrapper.get('[data-testid="inspector-tab-edit"]').trigger('click')
        const incomingSection = wrapper.get('[data-testid="logbook-incoming-deps-panel"]')
        expect(incomingSection.text()).toContain('Prod SQL 01 / CoreERP')
        await wrapper.get('[data-testid="incoming-dep-goto-dep-in-1"]').trigger('click')
        expect(wrapper.emitted('go-to-source')?.[0]?.[0]).toMatchObject({ id: 'dep-in-1' })
      } finally {
        wrapper.unmount()
      }
    })

    it('renders read-only saved_query card with Open in RO Queries enabled even under disable_adhoc_queries=true', async () => {
      const appStore = useAppStore()
      const openSavedSpy = vi.spyOn(appStore, 'openSavedQueryById')
      appStore.status = {
        ...appStore.status,
        enterprise_policy: {
          active: true,
          source: 'registry',
          organization_name: 'Acme',
          block_amber_override: false,
          disable_adhoc_queries: true,
          require_ticket_for_amber: false,
          require_tls_strict: false,
          disable_remote_ai: false,
          enforce_host_redaction: false,
        },
      }

      const wrapper = mount(LogbookInspectorPanel, {
        props: {
          selected: null,
          selectedSavedQuery: makeSavedQuery(),
          servers: [makeServer()],
          databasesByServer: {},
          annotations: [],
          dependencies: [],
          bookmarks: [],
          descDraft: '',
          savingDesc: false,
          savingDep: false,
        },
      })
      await flushPromises()

      expect(wrapper.find('[data-testid="inspector-saved-query-card"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="saved-query-policy-readonly-hint"]').exists()).toBe(true)
      const openBtn = wrapper.get<HTMLButtonElement>('[data-testid="inspector-open-saved-query-btn"]')
      expect(openBtn.element.disabled).toBe(false)
      await openBtn.trigger('click')
      expect(openSavedSpy).toHaveBeenCalledWith('sq-1')
    })

    it('preserves existing editor testids, drafts, columns, FKs, and contextual view buttons', async () => {
      const srv = makeServer()
      const db = makeDatabase()
      const wrapper = mount(LogbookInspectorPanel, {
        props: {
          selected: {
            kind: 'object',
            canonicalKey: 'srv-1/CoreERP/dbo.Orders',
            label: 'Prod SQL 01 / CoreERP / dbo.Orders',
            serverId: 'srv-1',
            serverName: 'Prod SQL 01',
            databaseId: 'db-1',
            databaseName: 'CoreERP',
            objectId: 'obj-orders',
            schemaName: 'dbo',
            objectName: 'Orders',
            columnName: '',
            foreignKeys: [
              {
                id: 'fk-1',
                database_id: 'db-1',
                constraint_name: 'FK_Orders_Cust',
                src_object_id: 'obj-orders',
                src_column: 'CustomerId',
                dst_object_id: 'obj-cust',
                dst_column: 'Id',
              },
            ],
          },
          selectedSavedQuery: null,
          servers: [srv],
          databasesByServer: { 'srv-1': [db] },
          annotations: [
            {
              id: 'draft-1',
              target_kind: 'object',
              target_key: 'srv-1/CoreERP/dbo.Orders',
              notes: 'Borrador IA tabla pedidos',
              source: 'ai_draft',
              revision: 1,
              updated_at: '',
            },
          ],
          dependencies: [],
          bookmarks: [],
          selectedObjectColumns: [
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
          descDraft: 'Tabla de pedidos',
          savingDesc: false,
          savingDep: false,
        },
      })

      expect(wrapper.find('[data-testid="logbook-object-columns"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="logbook-dep-form"]').exists()).toBe(true)
      expect(wrapper.text()).toContain('FK_Orders_Cust')

      await wrapper.get('[data-testid="logbook-desc-input"]').setValue('Nueva nota')
      expect(wrapper.emitted('update:descDraft')?.[0]).toEqual(['Nueva nota'])

      await wrapper.get('[data-testid="logbook-save-desc-btn"]').trigger('click')
      expect(wrapper.emitted('save-desc')).toHaveLength(1)

      await wrapper.get('[data-testid="accept-draft-btn-draft-1"]').trigger('click')
      expect(wrapper.emitted('accept-draft')?.[0]?.[0]).toMatchObject({ id: 'draft-1' })

      await wrapper.get('[data-testid="discard-draft-btn-draft-1"]').trigger('click')
      expect(wrapper.emitted('discard-draft')?.[0]?.[0]).toMatchObject({ id: 'draft-1' })

      await wrapper.get('[data-testid="inspector-view-in-db-btn"]').trigger('click')
      expect(wrapper.emitted('view-in-db')).toHaveLength(1)

      await wrapper.get('[data-testid="inspector-view-in-tree-btn"]').trigger('click')
      expect(wrapper.emitted('view-in-tree')).toHaveLength(1)
    })
  })

  describe('LogbookSearchBar', () => {
    it('expands More filters, toggles Only documented, clears chips in 1 click, and resets databaseId on server change', async () => {
      const srv1 = makeServer('srv-1', 'Prod SQL 01')
      const srv2 = makeServer('srv-2', 'BI Warehouse')
      const databases: LogbookOverview['databases'] = [
        {
          server_id: 'srv-1',
          server_name: 'Prod SQL 01',
          server_engine: 'mssql',
          database_id: 'db-1',
          database_name: 'CoreERP',
          canonical_key: 'srv-1/CoreERP',
          human_note: '',
          has_ai_draft: false,
          marker: '',
          object_count: 1,
          routine_count: 0,
          documented_objects: 0,
          documented_columns: 0,
          documented_routines: 0,
          saved_query_count: 0,
          outgoing_dep_count: 0,
          incoming_dep_count: 0,
          updated_at: '',
        },
        {
          server_id: 'srv-2',
          server_name: 'BI Warehouse',
          server_engine: 'postgres',
          database_id: 'db-2',
          database_name: 'Analytics',
          canonical_key: 'srv-2/Analytics',
          human_note: '',
          has_ai_draft: false,
          marker: '',
          object_count: 1,
          routine_count: 0,
          documented_objects: 0,
          documented_columns: 0,
          documented_routines: 0,
          saved_query_count: 0,
          outgoing_dep_count: 0,
          incoming_dep_count: 0,
          updated_at: '',
        },
      ]

      const wrapper = mount(LogbookSearchBar, {
        props: {
          query: '',
          serverId: 'srv-1',
          databaseId: 'db-1',
          kind: '',
          marker: 'critical',
          onlyDocumented: false,
          docStatus: 'all',
          hasDependencies: false,
          schemaName: '',
          dataType: '',
          matchIn: [],
          sortBy: 'relevance',
          servers: [srv1, srv2],
          databases,
          availableSchemas: ['dbo', 'sales'],
        },
      })

      // Database dropdown filtered to srv-1
      const dbOptions = wrapper.get('[data-testid="logbook-filter-database"]').findAll('option')
      expect(dbOptions.map((o) => o.element.value)).toEqual(['', 'db-1'])

      // Toggle Only documented
      await wrapper.get('[data-testid="logbook-only-documented-btn"]').trigger('click')
      expect(wrapper.emitted('update:onlyDocumented')?.[0]).toEqual([true])

      // Expand More filters and select matchIn='notes'
      expect(wrapper.find('[data-testid="logbook-more-filters-panel"]').exists()).toBe(false)
      await wrapper.get('[data-testid="logbook-more-filters-btn"]').trigger('click')
      expect(wrapper.find('[data-testid="logbook-more-filters-panel"]').exists()).toBe(true)

      await wrapper.get('[data-testid="logbook-filter-match-in"]').setValue('notes')
      expect(wrapper.emitted('update:matchIn')?.[0]).toEqual([['human_note', 'ai_draft', 'native_desc']])

      // Changing serverId clears databaseId
      await wrapper.get('[data-testid="logbook-filter-server"]').setValue('srv-2')
      expect(wrapper.emitted('update:serverId')?.[0]).toEqual(['srv-2'])
      expect(wrapper.emitted('update:databaseId')?.[0]).toEqual([''])

      // Removing marker chip in 1 click resets marker to 'all'
      await wrapper.get('[data-testid="remove-filter-chip-marker"]').trigger('click')
      expect(wrapper.emitted('update:marker')?.[0]).toEqual(['all'])

      // Clear filters button emits reset-filters
      await wrapper.get('[data-testid="logbook-clear-filters-btn"]').trigger('click')
      expect(wrapper.emitted('reset-filters')).toHaveLength(1)

      // focusInput exposed for keyboard shortcuts
      expect(typeof (wrapper.vm as { focusInput?: unknown }).focusInput).toBe('function')
    })

    it('renders removable multi-kind chip, syncs synthetic kind select, and emits single primary updates for docStatus/onlyDocumented', async () => {
      const wrapper = mount(LogbookSearchBar, {
        props: {
          query: '',
          serverId: '',
          databaseId: 'db-1',
          kind: '',
          kinds: ['object', 'routine'],
          marker: 'all',
          onlyDocumented: false,
          docStatus: 'undocumented',
          hasDependencies: false,
          schemaName: '',
          dataType: '',
          matchIn: [],
          sortBy: 'relevance',
          servers: [makeServer()],
          databases: [],
        },
      })

      const kindChip = wrapper.get('[data-testid="active-filter-chip-kind"]')
      expect(kindChip.text()).toContain('Tablas y vistas, SPs y rutinas')

      const kindSelect = wrapper.get<HTMLSelectElement>('[data-testid="logbook-filter-kind"]')
      expect(kindSelect.element.selectedOptions[0]?.textContent?.trim()).toContain('Tablas y vistas, SPs y rutinas')

      await wrapper.get('[data-testid="remove-filter-chip-kind"]').trigger('click')
      expect(wrapper.emitted('update:kinds')?.[0]).toEqual([[]])
      expect(wrapper.emitted('update:kind')?.[0]).toEqual([''])

      await kindSelect.setValue('column')
      expect(wrapper.emitted('update:kind')?.[1]).toEqual(['column'])
      expect(wrapper.emitted('update:kinds')?.[1]).toEqual([['column']])

      // Toggling onlyDocumented while docStatus='undocumented' emits only primary update:onlyDocumented
      await wrapper.get('[data-testid="logbook-only-documented-btn"]').trigger('click')
      expect(wrapper.emitted('update:onlyDocumented')).toEqual([[true]])
      expect(wrapper.emitted('update:docStatus')).toBeUndefined()

      // Clearing docStatus chip when docStatus='documented' & onlyDocumented=true emits only update:docStatus
      await wrapper.setProps({ docStatus: 'documented', onlyDocumented: true })
      await wrapper.get('[data-testid="remove-filter-chip-docStatus"]').trigger('click')
      expect(wrapper.emitted('update:docStatus')).toEqual([['all']])
      expect(wrapper.emitted('update:onlyDocumented')).toEqual([[true]])
    })
  })

  describe('Independent scroll containers & database lifecycle status', () => {
    it('renders independent scroll regions and filters overview databases by quick search and lifecycle status', async () => {
      const ov: LogbookOverview = {
        databases: [
          {
            server_id: 'srv-1',
            server_name: 'Prod SQL 01',
            server_engine: 'mssql',
            database_id: 'db-1',
            database_name: 'CoreERP',
            canonical_key: 'srv-1/CoreERP',
            human_note: 'BD principal',
            has_ai_draft: false,
            marker: 'critical',
            db_status: 'active',
            object_count: 5,
            routine_count: 2,
            documented_objects: 2,
            documented_columns: 1,
            documented_routines: 0,
            saved_query_count: 0,
            outgoing_dep_count: 0,
            incoming_dep_count: 0,
            updated_at: '2026-12-09T00:00:00Z',
          },
          {
            server_id: 'srv-1',
            server_name: 'Prod SQL 01',
            server_engine: 'mssql',
            database_id: 'db-2',
            database_name: 'LegacyBackup2021',
            canonical_key: 'srv-1/LegacyBackup2021',
            human_note: '',
            has_ai_draft: false,
            marker: '',
            db_status: 'decommissioned',
            object_count: 2,
            routine_count: 0,
            documented_objects: 0,
            documented_columns: 0,
            documented_routines: 0,
            saved_query_count: 0,
            outgoing_dep_count: 0,
            incoming_dep_count: 0,
            updated_at: '2026-12-09T00:00:00Z',
          },
          {
            server_id: 'srv-1',
            server_name: 'Prod SQL 01',
            server_engine: 'mssql',
            database_id: 'db-3',
            database_name: 'SinClasificarDB',
            canonical_key: 'srv-1/SinClasificarDB',
            human_note: '',
            has_ai_draft: false,
            marker: '',
            db_status: '',
            object_count: 1,
            routine_count: 0,
            documented_objects: 0,
            documented_columns: 0,
            documented_routines: 0,
            saved_query_count: 0,
            outgoing_dep_count: 0,
            incoming_dep_count: 0,
            updated_at: '2026-12-09T00:00:00Z',
          },
        ],
        active_database: {
          server_id: 'srv-1',
          server_name: 'Prod SQL 01',
          server_engine: 'mssql',
          database_id: 'db-2',
          database_name: 'LegacyBackup2021',
          canonical_key: 'srv-1/LegacyBackup2021',
          human_note: '',
          ai_drafts: [],
          marker: '',
          db_status: 'decommissioned',
          total_objects: 2,
          total_routines: 0,
          documented_object_count: 0,
          documented_column_count: 0,
          documented_routine_count: 0,
          undocumented_object_count: 2,
          undocumented_routine_count: 0,
          documented_objects: [],
          documented_routines: [],
          database_dependencies: [],
          incoming_dependencies: [],
          saved_queries: [],
        },
      }

      const wrapper = mount(LogbookDatabaseOverview, {
        props: { overview: ov, selectedKey: 'database|srv-1/LegacyBackup2021' },
      })

      expect(wrapper.find('[data-testid="overview-db-list-scroll"]').classes()).toContain('overflow-y-auto')
      expect(wrapper.find('[data-testid="overview-sheet-scroll"]').classes()).toContain('overflow-y-auto')
      expect(wrapper.get('[data-testid="overview-db-status-badge-db-2"]').text()).toContain('Dada de baja')
      expect(wrapper.get('[data-testid="overview-active-db-status-badge"]').text()).toContain('Dada de baja')

      // Filter by status = decommissioned
      await wrapper.get('[data-testid="overview-db-status-filter"]').setValue('decommissioned')
      expect(wrapper.find('[data-testid="overview-db-card-db-2"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="overview-db-card-db-1"]').exists()).toBe(false)
      expect(wrapper.find('[data-testid="overview-db-card-db-3"]').exists()).toBe(false)

      // Filter by status = unclassified
      await wrapper.get('[data-testid="overview-db-status-filter"]').setValue('unclassified')
      expect(wrapper.find('[data-testid="overview-db-card-db-3"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="overview-db-card-db-2"]').exists()).toBe(false)

      // Filter by quick name search
      await wrapper.get('[data-testid="overview-db-status-filter"]').setValue('all')
      await wrapper.get('[data-testid="overview-db-quick-filter"]').setValue('coreerp')
      expect(wrapper.find('[data-testid="overview-db-card-db-1"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="overview-db-card-db-2"]').exists()).toBe(false)
    })

    it('lets users declare and clear a database lifecycle status in LogbookInspectorPanel while preserving existing marker and tags', async () => {
      const base = createFallbackMockApi()
      const upsertSpy = vi.fn(async (req) => ({ ...req, id: req.id || 'bm-db-1' }))
      setApiOverride({ ...base, upsertCatalogBookmark: upsertSpy } as TejonApi)

      const existingBookmark = {
        id: 'bm-db-1',
        target_kind: 'database',
        target_id: 'db-1',
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'Prod SQL 01 / CoreERP',
        group_name: 'Finanzas',
        tags: ['marker:important', 'legacy'],
        is_favorite: true,
        recommended_account: 'tejon_ro',
        notes: 'No borrar todavía',
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      }

      const wrapper = mount(LogbookInspectorPanel, {
        props: {
          selected: {
            kind: 'database',
            canonicalKey: 'srv-1/CoreERP',
            label: 'Prod SQL 01 / CoreERP',
            serverId: 'srv-1',
            serverName: 'Prod SQL 01',
            databaseId: 'db-1',
            databaseName: 'CoreERP',
            objectId: '',
            schemaName: '',
            objectName: '',
            columnName: '',
          },
          servers: [makeServer()],
          databasesByServer: { 'srv-1': [makeDatabase()] },
          annotations: [],
          dependencies: [],
          bookmarks: [existingBookmark],
          descDraft: '',
          savingDesc: false,
          savingDep: false,
        },
      })

      expect(wrapper.find('[data-testid="db-status-selector"]').exists()).toBe(true)
      expect(wrapper.get('[data-testid="inspector-panel-edit"]').classes()).toContain('lg:overflow-y-auto')
      expect(wrapper.get('[data-testid="inspector-panel-ask"]').classes()).toContain('lg:overflow-y-auto')

      await wrapper.get('[data-testid="db-status-btn-decommissioned"]').trigger('click')
      await flushPromises()

      expect(upsertSpy).toHaveBeenCalledTimes(1)
      const savedPayload = upsertSpy.mock.calls[0]?.[0]
      expect(savedPayload.tags).toEqual(['db_status:decommissioned', 'marker:important', 'legacy'])
      expect(savedPayload.group_name).toBe('Finanzas')
      expect(savedPayload.is_favorite).toBe(true)
      expect(wrapper.emitted('bookmark-saved')?.[0]?.[0]).toMatchObject({
        target_kind: 'database',
        target_id: 'db-1',
      })

      // Updating bookmarks prop reflects badge and clicking same status clears it
      await wrapper.setProps({
        bookmarks: [{ ...existingBookmark, tags: ['db_status:decommissioned', 'marker:important', 'legacy'] }],
      })
      expect(wrapper.get('[data-testid="inspector-db-status-badge"]').text()).toContain('Dada de baja')

      await wrapper.get('[data-testid="db-status-btn-decommissioned"]').trigger('click')
      await flushPromises()
      expect(upsertSpy.mock.calls[1]?.[0]?.tags).toEqual(['marker:important', 'legacy'])
    })
  })

  describe('Catalog tree order, application label and quicker descriptions', () => {
    const SORT_KEY = 'tejonmap.logbook.treeSort'
    type TreeProps = InstanceType<typeof LogbookTreePanel>['$props']

    function treeProps(over: Partial<TreeProps> = {}): TreeProps {
      return {
        servers: [makeServer()],
        databasesByServer: {},
        catalogByDb: {},
        columnsByObj: {},
        annotations: [],
        dependencies: [],
        bookmarks: [],
        expandedServers: { 'srv-1': true },
        expandedDbs: {},
        expandedObjs: {},
        loadingDbs: {},
        loadingObjs: {},
        selectedKey: '',
        loading: false,
        hideLocalFilters: true,
        ...over,
      }
    }

    function makeBookmark(targetKind: string, targetId: string, tags: string[], isFavorite = false): CatalogBookmarkRecord {
      return {
        id: `bm-${targetId}`,
        target_kind: targetKind,
        target_id: targetId,
        server_id: 'srv-1',
        database_id: targetKind === 'database' ? targetId : '',
        label: targetId,
        group_name: 'Finanzas',
        tags,
        is_favorite: isFavorite,
        recommended_account: 'tejon_ro',
        notes: 'No borrar todavía',
        created_at: '2026-12-01T00:00:00Z',
        updated_at: '2026-12-01T00:00:00Z',
      }
    }

    const dbSelection: LogbookNodeSelection = {
      kind: 'database',
      canonicalKey: 'srv-1/CoreERP',
      label: 'Prod SQL 01 / CoreERP',
      serverId: 'srv-1',
      serverName: 'Prod SQL 01',
      databaseId: 'db-1',
      databaseName: 'CoreERP',
      objectId: '',
      schemaName: '',
      objectName: '',
      columnName: '',
    }

    const DB_NODES = '[data-testid^="logbook-node-database-"]'
    const dbIds = (nodes: DOMWrapper<Element>[]) => nodes.map((n) => n.attributes('data-testid')?.slice(-4))

    it('lists favorites and markers first by default, keeps deprecated last, and remembers the alphabetical choice', async () => {
      window.localStorage.removeItem(SORT_KEY)
      const names = ['Alfa', 'Beta', 'Clientes', 'Delta', 'Erp', 'Fiscal']
      const props = treeProps({
        databasesByServer: { 'srv-1': names.map((name) => makeDatabase(`db-${name[0]!.toLowerCase()}`, 'srv-1', name)) },
        bookmarks: [
          makeBookmark('database', 'db-b', ['marker:deprecated'], true),
          makeBookmark('database', 'db-c', ['app:CRM']),
          makeBookmark('database', 'db-d', [], true),
          makeBookmark('database', 'DB-E', ['marker:critical'], true),
          makeBookmark('database', 'db-f', ['marker:review']),
          // Same id under another kind must not reorder databases.
          makeBookmark('object', 'db-a', ['marker:critical'], true),
        ],
      })

      const wrapper = mount(LogbookTreePanel, { props })
      expect(wrapper.get<HTMLSelectElement>('[data-testid="logbook-tree-sort"]').element.value).toBe('marked')
      expect(dbIds(wrapper.findAll(DB_NODES))).toEqual(['db-e', 'db-d', 'db-f', 'db-a', 'db-c', 'db-b'])

      await wrapper.get('[data-testid="logbook-tree-sort"]').setValue('alpha')
      expect(dbIds(wrapper.findAll(DB_NODES))).toEqual(['db-a', 'db-b', 'db-c', 'db-d', 'db-e', 'db-f'])
      expect(window.localStorage.getItem(SORT_KEY)).toBe('alpha')
      wrapper.unmount()

      const remounted = mount(LogbookTreePanel, { props })
      expect(dbIds(remounted.findAll(DB_NODES))).toEqual(['db-a', 'db-b', 'db-c', 'db-d', 'db-e', 'db-f'])
      window.localStorage.removeItem(SORT_KEY)
    })

    it('shows the application label in parentheses and matches it from the tree filter', async () => {
      const wrapper = mount(LogbookTreePanel, {
        props: treeProps({
          databasesByServer: { 'srv-1': [makeDatabase('db-1', 'srv-1', 'CoreERP'), makeDatabase('db-2', 'srv-1', 'Nomina')] },
          bookmarks: [makeBookmark('database', 'db-1', ['marker:review', 'app:Facturación'])],
        }),
      })

      expect(wrapper.get('[data-testid="logbook-node-database-db-1"]').text()).toContain('CoreERP (Facturación)')
      expect(wrapper.get('[data-testid="logbook-node-database-db-2"]').text()).not.toContain('(')

      await wrapper.setProps({
        externalFilters: { searchText: 'factur', withoutDescOnly: false, withDepsOnly: false, markerFilter: 'all' },
      })
      expect(wrapper.find('[data-testid="logbook-node-database-db-1"]').exists()).toBe(true)
      expect(wrapper.find('[data-testid="logbook-node-database-db-2"]').exists()).toBe(false)
    })

    it('saves, keeps and clears the application label without losing favorite, marker, status or custom tags', async () => {
      const base = createFallbackMockApi()
      const upsertSpy = vi.fn(async (req: CatalogBookmarkRecord) => ({ ...req, id: req.id || 'bm-new' }))
      setApiOverride({ ...base, upsertCatalogBookmark: upsertSpy } as TejonApi)
      const existing = makeBookmark('database', 'db-1', ['db_status:active', 'marker:important', 'legacy'], true)
      const labelled = [...existing.tags, 'app:Facturación']
      const inspectorProps = {
        selected: dbSelection,
        servers: [makeServer()],
        databasesByServer: { 'srv-1': [makeDatabase()] },
        annotations: [],
        dependencies: [],
        descDraft: '',
        savingDesc: false,
        savingDep: false,
      }

      const wrapper = mount(LogbookInspectorPanel, { props: { ...inspectorProps, bookmarks: [existing] } })
      const input = wrapper.get<HTMLInputElement>('[data-testid="logbook-app-label-input"]')
      expect(input.element.value).toBe('')
      expect(input.attributes('maxlength')).toBe('60')

      await input.setValue('  Facturación  ')
      await input.trigger('keydown', { key: 'Enter' })
      await flushPromises()
      expect(upsertSpy.mock.calls[0]?.[0]).toMatchObject({
        id: 'bm-db-1',
        target_kind: 'database',
        target_id: 'db-1',
        tags: labelled,
        is_favorite: true,
        group_name: 'Finanzas',
        recommended_account: 'tejon_ro',
        notes: 'No borrar todavía',
      })
      expect(wrapper.find('[data-testid="logbook-app-label-saved"]').exists()).toBe(true)
      expect(wrapper.emitted('bookmark-saved')).toHaveLength(1)

      await wrapper.setProps({ bookmarks: [{ ...existing, tags: labelled }] })
      expect(wrapper.get('[data-testid="inspector-app-label"]').text()).toBe('(Facturación)')
      expect(input.element.value).toBe('Facturación')

      // The generic bookmark control rebuilds tags from its visible text: the label must survive.
      await wrapper.get('[data-testid="marker-tier-critical"]').trigger('click')
      await flushPromises()
      expect(upsertSpy.mock.calls[1]?.[0]?.tags).toEqual(['db_status:active', 'marker:critical', 'legacy', 'app:Facturación'])

      await input.setValue('')
      await input.trigger('blur')
      await flushPromises()
      expect(upsertSpy.mock.calls[2]?.[0]?.tags).toEqual(existing.tags)
      expect(upsertSpy.mock.calls[2]?.[0]?.is_favorite).toBe(true)

      // A node without bookmark gets one created just for the label.
      const fresh = mount(LogbookInspectorPanel, { props: { ...inspectorProps, bookmarks: [] } })
      await fresh.get('[data-testid="logbook-app-label-input"]').setValue('CRM')
      await fresh.get('[data-testid="logbook-app-label-input"]').trigger('blur')
      await flushPromises()
      expect(upsertSpy.mock.calls[3]?.[0]).toMatchObject({
        id: '',
        target_kind: 'database',
        target_id: 'db-1',
        tags: ['app:CRM'],
        is_favorite: false,
      })
    })

    it('saves descriptions with Ctrl+Enter, shows unsaved/saved state, and edits several column notes in a row', async () => {
      const makeColumn = (id: string, name: string): ColumnRecord => ({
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
      const makeNote = (kind: string, key: string, notes: string): AnnotationRecord => ({
        id: `ann-${key}`,
        target_kind: kind,
        target_key: key,
        notes,
        source: 'human',
        revision: 1,
        updated_at: '',
      })
      const annotations = [
        makeNote('object', 'srv-1/CoreERP/dbo.Orders', 'Tabla de pedidos'),
        makeNote('column', 'srv-1/CoreERP/dbo.Orders.OrderId', 'Identificador'),
      ]

      const wrapper = mount(LogbookInspectorPanel, {
        attachTo: document.body,
        props: {
          selected: {
            ...dbSelection,
            kind: 'object',
            canonicalKey: 'srv-1/CoreERP/dbo.Orders',
            label: 'Prod SQL 01 / CoreERP / dbo.Orders',
            objectId: 'obj-orders',
            schemaName: 'dbo',
            objectName: 'Orders',
          },
          servers: [makeServer()],
          databasesByServer: { 'srv-1': [makeDatabase()] },
          annotations,
          dependencies: [],
          bookmarks: [],
          selectedObjectColumns: [makeColumn('col-1', 'OrderId'), makeColumn('col-2', 'Cliente')],
          descDraft: 'Tabla de pedidos',
          savingDesc: false,
          savingDep: false,
        },
      })

      // Main description: clean state has no discard button, dirty state offers it.
      expect(wrapper.find('[data-testid="logbook-discard-desc-btn"]').exists()).toBe(false)
      await wrapper.setProps({ descDraft: 'Tabla de pedidos v2' })
      expect(wrapper.find('[data-testid="logbook-desc-dirty"]').exists()).toBe(true)
      await wrapper.get('[data-testid="logbook-discard-desc-btn"]').trigger('click')
      expect(wrapper.emitted('update:descDraft')?.at(-1)).toEqual(['Tabla de pedidos'])

      const descInput = wrapper.get('[data-testid="logbook-desc-input"]')
      await descInput.trigger('keydown', { key: 'Enter' })
      expect(wrapper.emitted('save-desc')).toBeUndefined()
      await descInput.trigger('keydown', { key: 'Enter', ctrlKey: true })
      expect(wrapper.emitted('save-desc')).toHaveLength(1)

      await wrapper.setProps({ descDraft: 'Tabla de pedidos', descSaved: true })
      expect(wrapper.get('[data-testid="logbook-desc-saved"]').text()).toBe('Guardado')

      // Column notes: one toggle, then every column is editable in place.
      await wrapper.get('[data-testid="logbook-describe-columns-btn"]').trigger('click')
      expect(wrapper.find('[data-testid="logbook-object-columns"]').exists()).toBe(false)
      const orderId = wrapper.get<HTMLInputElement>('[data-testid="logbook-colnote-input-OrderId"]')
      const cliente = wrapper.get<HTMLInputElement>('[data-testid="logbook-colnote-input-Cliente"]')
      expect(orderId.element.value).toBe('Identificador')
      expect(cliente.element.value).toBe('')

      // Esc undoes the edit and leaving the field then saves nothing.
      await orderId.setValue('otra cosa')
      await orderId.trigger('keydown', { key: 'Escape' })
      expect(orderId.element.value).toBe('Identificador')
      await orderId.trigger('blur')
      expect(wrapper.emitted('save-column-desc')).toBeUndefined()

      // Enter jumps to the next column; leaving the field is what saves.
      orderId.element.focus()
      await orderId.setValue('Identificador del pedido')
      await orderId.trigger('keydown', { key: 'Enter' })
      expect(document.activeElement).toBe(cliente.element)
      await orderId.trigger('blur')
      await cliente.setValue('Nombre comercial ')
      await cliente.trigger('blur')
      const saves = (wrapper.emitted('save-column-desc') ?? []).map((args) => args[0])
      expect(saves).toContainEqual({ target_key: 'srv-1/CoreERP/dbo.Orders.OrderId', notes: 'Identificador del pedido' })
      expect(saves.at(-1)).toEqual({ target_key: 'srv-1/CoreERP/dbo.Orders.Cliente', notes: 'Nombre comercial' })

      expect(wrapper.find('[data-testid="logbook-colnote-saved-Cliente"]').exists()).toBe(false)
      await wrapper.setProps({
        annotations: [...annotations, makeNote('column', 'srv-1/CoreERP/dbo.Orders.Cliente', 'Nombre comercial')],
      })
      expect(wrapper.find('[data-testid="logbook-colnote-saved-Cliente"]').exists()).toBe(true)
      wrapper.unmount()
    })

    it('links existing apps, creates & links a new app, unlinks, and promotes a short app: label', async () => {
      const saveApplication = vi.fn().mockResolvedValue({
        id: 'app-new',
        name: 'Portal Nuevo',
        slug: 'portal-nuevo',
        kind: 'application',
        environment: '',
        criticality: 'medium',
        lifecycle: 'active',
        owner: '',
        repo_url: '',
        tags: [],
        notes: '',
        asset_count: 0,
        created_at: '',
        updated_at: '',
      })
      const saveApplicationAssets = vi.fn().mockResolvedValue([])
      const unlinkApplicationAsset = vi.fn().mockResolvedValue(undefined)
      const upsertCatalogBookmark = vi.fn().mockImplementation(async (rec) => ({ ...rec, id: rec.id || 'bm-1' }))

      setApiOverride({
        ...createFallbackMockApi(),
        saveApplication,
        saveApplicationAssets,
        unlinkApplicationAsset,
        upsertCatalogBookmark,
      })

      const apps = [
        {
          id: 'app-erp',
          name: 'ERP Contable',
          slug: 'erp-contable',
          kind: 'application',
          environment: 'production',
          criticality: 'critical',
          lifecycle: 'active',
          owner: '',
          repo_url: '',
          tags: [],
          notes: '',
          asset_count: 1,
          created_at: '',
          updated_at: '',
        },
      ]
      const existingBm: CatalogBookmarkRecord = {
        id: 'bm-db-1',
        target_kind: 'database',
        target_id: 'db-1',
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'Prod SQL 01 / CoreERP',
        group_name: '',
        tags: ['app:Facturación'],
        is_favorite: true,
        recommended_account: '',
        notes: '',
        created_at: '',
        updated_at: '',
      }

      const wrapper = mount(LogbookInspectorPanel, {
        props: {
          selected: dbSelection,
          servers: [makeServer()],
          databasesByServer: { 'srv-1': [makeDatabase()] },
          annotations: [],
          dependencies: [],
          bookmarks: [existingBm],
          applications: apps,
          assetAppLinks: [],
          descDraft: '',
          savingDesc: false,
          savingDep: false,
        },
      })

      // 1) Link an existing application from dropdown
      const linkInput = wrapper.get('[data-testid="logbook-link-app-input"]')
      await linkInput.trigger('focus')
      await wrapper.get('[data-testid="logbook-link-app-opt-app-erp"]').trigger('mousedown')
      await flushPromises()
      expect(saveApplicationAssets).toHaveBeenCalledWith(
        expect.objectContaining({
          application_id: 'app-erp',
          items: [expect.objectContaining({ asset_kind: 'database', asset_key: 'srv-1/CoreERP' })],
        })
      )
      expect(wrapper.emitted('apps-changed')).toHaveLength(1)

      // 2) Create & link a brand-new application inline
      await linkInput.trigger('focus')
      await linkInput.setValue('Portal Nuevo')
      await wrapper.get('[data-testid="logbook-create-link-app-btn"]').trigger('mousedown')
      await flushPromises()
      expect(saveApplication).toHaveBeenCalledWith(expect.objectContaining({ name: 'Portal Nuevo' }))
      expect(saveApplicationAssets).toHaveBeenLastCalledWith(
        expect.objectContaining({ application_id: 'app-new' })
      )

      // 3) Promote legacy short label "Facturación" -> creates/links app and clears app: tag
      await wrapper.get('[data-testid="logbook-promote-label-btn"]').trigger('click')
      await flushPromises()
      expect(saveApplication).toHaveBeenCalledWith(expect.objectContaining({ name: 'Facturación' }))
      expect(upsertCatalogBookmark).toHaveBeenCalledWith(
        expect.objectContaining({ target_id: 'db-1', tags: [] })
      )

      // 4) Render linked chip and unlink it
      await wrapper.setProps({
        assetAppLinks: [
          {
            application_id: 'app-erp',
            application_name: 'ERP Contable',
            criticality: 'critical',
            asset_kind: 'database',
            asset_key: 'srv-1/CoreERP',
            usage_role: 'uses',
            database_id: 'db-1',
          },
        ],
      })
      expect(wrapper.find('[data-testid="logbook-linked-app-chip-app-erp"]').exists()).toBe(true)
      await wrapper.get('[data-testid="logbook-unlink-app-app-erp"]').trigger('click')
      await flushPromises()
      expect(unlinkApplicationAsset).not.toHaveBeenCalled()
      await wrapper.get('[data-testid="confirm-unlink-app-btn"]').trigger('click')
      await flushPromises()
      expect(unlinkApplicationAsset).toHaveBeenCalledWith('app-erp', 'database', 'srv-1/CoreERP')
    })

    it('shows storage sizing on servers, DBs, tables, and columns in LogbookTreePanel and sorts by size descending', async () => {
      window.localStorage.removeItem(SORT_KEY)
      const sSmall = { ...makeServer(), id: 'srv-s', name: 'SmallSrv', total_size_mb: 256 }
      const sBig = { ...makeServer(), id: 'srv-b', name: 'BigSrv', total_size_mb: 2048 }
      const dbSmall = { ...makeDatabase('db-s', 'srv-b', 'Tiny'), size_mb: 12.5 }
      const dbBig = {
        ...makeDatabase('db-b', 'srv-b', 'Huge'),
        size_mb: 1536,
        metadata_json: JSON.stringify({ storage: { data_mb: 1200, index_mb: 200, log_mb: 136 } }),
      }
      const tblSmall = {
        id: 'obj-s',
        database_id: 'db-b',
        schema_name: 'dbo',
        name: 'Lookup',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 50,
        description: '',
        is_encrypted: false,
        metadata_json: JSON.stringify({ storage: { total_mb: 2, data_mb: 1.5, index_mb: 0.5 } }),
        content_hash: '',
        last_seen_at: '',
      }
      const tblBig = {
        id: 'obj-b',
        database_id: 'db-b',
        schema_name: 'dbo',
        name: 'Documents',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 1048576,
        description: '',
        is_encrypted: false,
        metadata_json: JSON.stringify({
          storage: { total_mb: 640, data_mb: 300, index_mb: 40, lob_mb: 300, col_avg_width: { payload: 128 } },
        }),
        content_hash: '',
        last_seen_at: '',
      }

      const wrapper = mount(LogbookTreePanel, {
        props: treeProps({
          servers: [sSmall, sBig],
          databasesByServer: { 'srv-b': [dbSmall, dbBig], 'srv-s': [] },
          catalogByDb: { 'db-b': { objects: [tblSmall, tblBig], routines: [] } as never },
          columnsByObj: {
            'obj-b': [
              { id: 'c-id', object_id: 'obj-b', ordinal_pos: 1, name: 'id', data_type: 'bigint', is_nullable: false, is_pk: true, default_expr: '', description: '', check_or_enum_values: '' },
              { id: 'c-pay', object_id: 'obj-b', ordinal_pos: 2, name: 'payload', data_type: 'bytea', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
            ],
          },
          expandedServers: { 'srv-b': true },
          expandedDbs: { 'db-b': true },
          expandedObjs: { 'obj-b': true },
        }),
      })

      expect(wrapper.get('[data-testid="logbook-tree-srv-size-srv-b"]').text()).toBe('2.00 GB')
      expect(wrapper.get('[data-testid="logbook-tree-db-size-db-b"]').text()).toBe('1.50 GB')
      expect(wrapper.get('[data-testid="logbook-tree-obj-size-obj-b"]').text()).toBe('640.0 MB')
      expect(wrapper.get('[data-testid="logbook-col-size-c-id"]').text()).toBe('~8 B')
      expect(wrapper.get('[data-testid="logbook-col-heavy-c-pay"]').text()).toBe('Binario/LOB')
      expect(wrapper.get('[data-testid="logbook-col-size-c-pay"]').text()).toContain('128 B/fila')
      expect(wrapper.get('[data-testid="logbook-col-size-c-pay"]').text()).toContain('128.0 MB')

      await wrapper.get('[data-testid="logbook-tree-sort"]').setValue('size')
      expect(window.localStorage.getItem(SORT_KEY)).toBe('size')
      expect(wrapper.findAll('[data-testid^="logbook-node-server-"]').map((n) => n.attributes('data-testid'))).toEqual([
        'logbook-node-server-srv-b',
        'logbook-node-server-srv-s',
      ])
      expect(wrapper.findAll('[data-testid^="logbook-node-database-"]').map((n) => n.attributes('data-testid'))).toEqual([
        'logbook-node-database-db-b',
        'logbook-node-database-db-s',
      ])
      expect(wrapper.findAll('[data-testid^="logbook-node-object-"]').map((n) => n.attributes('data-testid'))).toEqual([
        'logbook-node-object-obj-b',
        'logbook-node-object-obj-s',
      ])
      window.localStorage.removeItem(SORT_KEY)
    })

    it('renders storage summary in LogbookInspectorPanel for DB, table, and column nodes', () => {
      const dbWithSize = {
        ...makeDatabase('db-1', 'srv-1', 'CoreERP'),
        size_mb: 1024,
        metadata_json: JSON.stringify({ storage: { data_mb: 800, index_mb: 124, log_mb: 100 } }),
      }
      const objWithSize = {
        id: 'obj-doc',
        database_id: 'db-1',
        schema_name: 'dbo',
        name: 'Documents',
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 1048576,
        description: '',
        is_encrypted: false,
        metadata_json: JSON.stringify({
          storage: { total_mb: 512, data_mb: 300, index_mb: 12, lob_mb: 200, col_avg_width: { body: 64 } },
        }),
        content_hash: '',
        last_seen_at: '',
      }
      const colBody = {
        id: 'col-body',
        object_id: 'obj-doc',
        ordinal_pos: 1,
        name: 'body',
        data_type: 'bytea',
        is_nullable: true,
        is_pk: false,
        default_expr: '',
        description: '',
        check_or_enum_values: '',
      }

      const dbWrapper = mount(LogbookInspectorPanel, {
        props: {
          selected: dbSelection,
          servers: [makeServer()],
          databasesByServer: { 'srv-1': [dbWithSize] },
          annotations: [],
          dependencies: [],
          bookmarks: [],
          descDraft: '',
          savingDesc: false,
          savingDep: false,
        },
      })
      expect(dbWrapper.get('[data-testid="inspector-storage-summary"]').text()).toContain('1.00 GB')
      expect(dbWrapper.get('[data-testid="inspector-storage-summary"]').text()).toContain('800.0 MB')

      const tblWrapper = mount(LogbookInspectorPanel, {
        props: {
          selected: { ...dbSelection, kind: 'object', objectId: 'obj-doc', schemaName: 'dbo', objectName: 'Documents', label: 'dbo.Documents' },
          servers: [makeServer()],
          databasesByServer: { 'srv-1': [dbWithSize] },
          selectedObjectRecord: objWithSize,
          selectedObjectColumns: [colBody],
          annotations: [],
          dependencies: [],
          bookmarks: [],
          descDraft: '',
          savingDesc: false,
          savingDep: false,
        },
      })
      expect(tblWrapper.get('[data-testid="inspector-storage-summary"]').text()).toContain('512.0 MB')
      expect(tblWrapper.get('[data-testid="inspector-storage-summary"]').text()).toContain('200.0 MB')
      expect(tblWrapper.get('[data-testid="logbook-object-columns-item-body"]').text()).toContain('Binario/LOB')

      const colWrapper = mount(LogbookInspectorPanel, {
        props: {
          selected: { ...dbSelection, kind: 'column', objectId: 'obj-doc', schemaName: 'dbo', objectName: 'Documents', columnName: 'body', label: 'dbo.Documents.body' },
          servers: [makeServer()],
          databasesByServer: { 'srv-1': [dbWithSize] },
          selectedObjectRecord: objWithSize,
          selectedColumnRecord: colBody,
          annotations: [],
          dependencies: [],
          bookmarks: [],
          descDraft: '',
          savingDesc: false,
          savingDep: false,
        },
      })
      expect(colWrapper.get('[data-testid="inspector-column-sizing"]').text()).toContain('Binario/LOB')
      expect(colWrapper.get('[data-testid="inspector-column-sizing"]').text()).toContain('64 B/fila')
      expect(colWrapper.get('[data-testid="inspector-column-sizing"]').text()).toContain('64.0 MB')
    })
  })
})
