import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import BaselineCreateModal from './components/BaselineCreateModal.vue'
import ContextRelationsDrawer from './components/ContextRelationsDrawer.vue'
import ExplorerSearchResultsCard from './components/ExplorerSearchResultsCard.vue'
import SmartContextPanel from './components/SmartContextPanel.vue'
import HistoryView from './views/HistoryView.vue'
import { resetApiOverride, setApiOverride } from './types/api'
import type { BaselineRecord, ScanDoneEvent, SearchObjectHit, ServerView } from './types/api'
import { createFallbackMockApi } from './types/mockApi'

function makeServer(id: string, name: string): ServerView {
  return {
    id,
    name,
    engine: 'mssql',
    host: '127.0.0.1',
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

function makeBaseline(id = 'bl-1'): BaselineRecord {
  return {
    id,
    server_id: 's1',
    database_id: 'd1',
    server_name: 'S1',
    engine: 'mssql',
    database_name: 'ERP',
    label: 'ERP snap',
    category: 'pre_deploy',
    notes: '',
    created_at: '2026-12-21T12:00:00Z',
    schema_hash: 'abc',
    content_hash: 'def',
    payload_bytes: 120,
    summary: {
      tables: 1,
      views: 0,
      columns: 1,
      foreign_keys: 0,
      routines: 0,
      permissions: 0,
      role_memberships: 0,
      annotations: 0,
      uncompressed_bytes: 200,
    },
  }
}

describe('PR 5 F28 & F35 UI notices', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetApiOverride()
  })

  it('F28: ContextRelationsDrawer shows translated warning banner for join_parse_truncated', () => {
    const wrapper = mount(ContextRelationsDrawer, {
      props: {
        discovery: {
          related_tables: [],
          missing_routine_tables: [],
          related_routines: [],
          related_queries: [],
          relations: [],
          dismissed_count: 0,
          warnings: ['join_parse_truncated|dbo.sp_big|512'],
        },
        loading: false,
        hasSelection: true,
      },
    })

    const banner = wrapper.find('[data-testid="relations-warnings-banner"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('dbo.sp_big')
    expect(banner.text()).toContain('512')
  })

  it('F35b: ExplorerSearchResultsCard uses exact truncation flags instead of >=100 heuristic', async () => {
    const makeObjs = (n: number): SearchObjectHit[] =>
      Array.from({ length: n }, (_, i) => ({
        id: `obj-${i}`,
        database_id: 'd1',
        schema_name: 'dbo',
        name: `item_${i}`,
        object_type: 'table',
        parent_object_id: '',
        row_estimate: 0,
        description: '',
        is_encrypted: false,
        metadata_json: '',
        content_hash: '',
        last_seen_at: '',
        server_id: 's1',
        server_name: 'S1',
        database_name: 'ERP',
      }))

    const wrapper = mount(ExplorerSearchResultsCard, {
      props: {
        results: {
          query: 'item_',
          objects: makeObjs(100),
          columns: [],
          routines: [],
          annotations: [],
          search_cap: 100,
          objects_truncated: false,
        },
      },
    })
    expect(wrapper.find('[data-testid="search-cap-notice"]').exists()).toBe(false)

    await wrapper.setProps({
      results: {
        query: 'item_',
        objects: makeObjs(100),
        columns: [],
        routines: [],
        annotations: [],
        search_cap: 100,
        objects_truncated: true,
      },
    })
    expect(wrapper.find('[data-testid="search-cap-notice"]').exists()).toBe(true)
  })

  it('F35c: SmartContextPanel displays warning when pasted SQL identifiers are truncated', async () => {
    setApiOverride({
      ...createFallbackMockApi(),
      suggestSmartContext: vi.fn(async () => ({
        query: 'SELECT ...',
        server_ids: [],
        database_ids: [],
        object_ids: [],
        routine_ids: [],
        saved_query_ids: [],
        labels: {},
        items: [],
        estimated_tokens: 0,
        token_budget: 6000,
        omitted_count: 0,
        identifiers_truncated: true,
        total_identifiers_input: 95,
        max_identifiers: 80,
      })),
    })

    const wrapper = mount(SmartContextPanel)
    await flushPromises()
    await wrapper.get('[data-testid="smart-context-mode-sql"]').trigger('click')
    await wrapper.get('textarea').setValue('SELECT col_a, col_b FROM main_tbl')
    await wrapper.get('[data-testid="smart-context-search-btn"]').trigger('click')
    await flushPromises()

    const warn = wrapper.find('[data-testid="smart-context-identifiers-truncated"]')
    expect(warn.exists()).toBe(true)
    expect(warn.text()).toContain('80')
    expect(warn.text()).toContain('95')
  })

  it('F35d: BaselineCreateModal keeps partial rescan warning visible on save failure and HistoryView shows dismissible banner on created', async () => {
    const listeners = new Map<string, (payload: unknown) => void>()
    const createFail = vi.fn(async () => {
      throw new Error('disk full')
    })
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer('s1', 'S1')]),
      listServerDatabases: vi.fn(async () => [
        {
          id: 'd1',
          server_id: 's1',
          name: 'ERP',
          state: 'ONLINE',
          accessible: true,
          owner: '',
          collation: '',
          size_mb: 1,
          metadata_json: '',
          last_seen_at: '',
        },
      ]),
      eventsOn: vi.fn((ev: string, cb: (p: unknown) => void) => {
        listeners.set(ev, cb)
        return () => listeners.delete(ev)
      }) as never,
      startScanWithOptions: vi.fn(async () => {
        listeners.get('scan:done')?.({
          scan_run_id: 'run-p1',
          server_id: 's1',
          status: 'partial',
          db_count: 1,
          warnings: ['missing VIEW DEFINITION'],
        } as ScanDoneEvent)
        return 'run-p1'
      }),
      createDatabaseBaseline: createFail,
    })

    const modal = mount(BaselineCreateModal, {
      props: { open: true, servers: [makeServer('s1', 'S1')], initialServerId: 's1', initialDatabaseId: 'd1' },
    })
    await flushPromises()
    await modal.get('input[value="rescan"]').setValue(true)
    await modal.get('form').trigger('submit')
    await flushPromises()

    expect(modal.find('[data-testid="baseline-rescan-partial-warning"]').exists()).toBe(true)
    expect(modal.text()).toContain('missing VIEW DEFINITION')

    // Now simulate successful save -> HistoryView receives warning and renders dismissible banner.
    const createOk = vi.fn(async () => makeBaseline('bl-partial'))
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer('s1', 'S1')]),
      listDatabaseBaselines: vi.fn(async () => []),
      listServerDatabases: vi.fn(async () => [
        {
          id: 'd1',
          server_id: 's1',
          name: 'ERP',
          state: 'ONLINE',
          accessible: true,
          owner: '',
          collation: '',
          size_mb: 1,
          metadata_json: '',
          last_seen_at: '',
        },
      ]),
      eventsOn: vi.fn((ev: string, cb: (p: unknown) => void) => {
        listeners.set(ev, cb)
        return () => listeners.delete(ev)
      }) as never,
      startScanWithOptions: vi.fn(async () => {
        listeners.get('scan:done')?.({
          scan_run_id: 'run-p2',
          server_id: 's1',
          status: 'partial',
          db_count: 1,
          warnings: ['timeout on stats'],
        } as ScanDoneEvent)
        return 'run-p2'
      }),
      createDatabaseBaseline: createOk,
    })

    const view = mount(HistoryView)
    await flushPromises()
    await view.get('[data-testid="new-baseline-btn"]').trigger('click')
    await flushPromises()
    await view.get('input[value="rescan"]').setValue(true)
    await view.get('[data-testid="baseline-create-modal"] form').trigger('submit')
    await flushPromises()

    const banner = view.find('[data-testid="history-warning-banner"]')
    expect(banner.exists()).toBe(true)
    expect(banner.text()).toContain('timeout on stats')
    await view.get('[data-testid="history-warning-dismiss-btn"]').trigger('click')
    expect(view.find('[data-testid="history-warning-banner"]').exists()).toBe(false)
  })
})
