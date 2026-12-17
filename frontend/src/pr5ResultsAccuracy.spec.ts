import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import BaselineCreateModal from './components/BaselineCreateModal.vue'
import BaselineDiffReport from './components/BaselineDiffReport.vue'
import CascadeChainPanel from './components/CascadeChainPanel.vue'
import DatabaseMatcherPanel from './components/DatabaseMatcherPanel.vue'
import LogbookAskAIPanel from './components/LogbookAskAIPanel.vue'
import ScanOptionsModal from './components/ScanOptionsModal.vue'
import ServerActivityCard from './components/ServerActivityCard.vue'
import { useI18n } from './i18n'
import { useAppStore } from './stores/app'
import { useServersStore } from './stores/servers'
import {
  resetApiOverride,
  setApiOverride,
  type AskAIResult,
  type BaselineRecord,
  type DatabaseRecord,
  type DiffReport,
  type SavedQueryRecord,
  type ScanDoneEvent,
  type ServerView,
} from './types/api'
import { createFallbackMockApi } from './types/mockApi'
import { formatLocalDateTimeLabel, localDateBoundToRFC3339 } from './utils/baselines'
import { formatCascadeTruncatedReason } from './utils/cascadeGraph'
import HistoryView from './views/HistoryView.vue'
import QueriesView from './views/QueriesView.vue'

function makeServer(id: string, name: string, audit: ServerView['last_audit_status'] = 'green'): ServerView {
  return {
    id,
    name,
    engine: 'mssql',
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
    last_audit_status: audit,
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

describe('PR 5 Results Accuracy (B5, B10, B11, B13, B16, B18, D23, D24, D25)', () => {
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

  it('B5: BaselineDiffReport renders notice when report.notes contains view_definitions_not_compared', () => {
    const report: DiffReport = {
      left: { kind: 'baseline', id: 'b1', label: 'A', server_name: 'S', engine: 'mssql', database_name: 'ERP', captured_at: '2026-12-16T00:00:00Z', schema_hash: 'h1' },
      right: { kind: 'current_db', id: 'd1', label: 'B', server_name: 'S', engine: 'mssql', database_name: 'ERP', captured_at: '2026-12-17T00:00:00Z', schema_hash: 'h1' },
      options: { ignore_whitespace: true, ignore_comments: true, ignore_schema: false, normalize_self_db_name: false, include_permissions: true },
      generated_at: '2026-12-17T00:00:00Z',
      summary: {
        total_changes: 0, breaking_count: 0, warning_count: 0, info_count: 0,
        objects_added: 0, objects_removed: 0, objects_modified: 0, objects_unchanged: 1,
        columns_added: 0, columns_removed: 0, columns_modified: 0,
        foreign_keys_added: 0, foreign_keys_removed: 0,
        routines_added: 0, routines_removed: 0, routines_modified: 0, routines_unchanged: 0,
        permissions_added: 0, permissions_removed: 0, permissions_modified: 0,
        memberships_added: 0, memberships_removed: 0,
        same_schema_hash: true, cross_database: false, cross_engine: false,
      },
      objects: [], foreign_keys: [], routines: [], permissions: [], role_memberships: [],
      notes: ['view_definitions_not_compared'],
    }
    const wrapper = mount(BaselineDiffReport, { props: { report } })
    expect(wrapper.find('[data-testid="diff-view-def-notice"]').exists()).toBe(true)
  })

  it('B10: localizes max_nodes and max_depth truncation reasons in Spanish instead of raw English', async () => {
    const { t } = useI18n()
    expect(formatCascadeTruncatedReason('max_nodes (120) reached', t)).toContain('120')
    expect(formatCascadeTruncatedReason('max_nodes (120) reached', t)).not.toContain('reached')
    expect(formatCascadeTruncatedReason('max_depth (4) reached', t)).toContain('4')
    expect(formatCascadeTruncatedReason('max_depth (4) reached', t)).not.toContain('reached')

    setApiOverride({
      ...createFallbackMockApi(),
      getExecutionCascade: vi.fn(async () => ({
        root_id: 'r1', root_kind: 'routine', server_id: 's1', server_name: 'S1', engine: 'mssql',
        direction: 'downstream', max_depth: 2, writes_only: true, nodes: [], edges: [],
        truncated_reason: 'max_nodes (120) reached',
        summary: {
          total_nodes: 120, total_edges: 119, max_depth_reached: 2, tables_affected: 10,
          triggers_hit: 2, routines_hit: 10, cross_db_hops: 0, cycles_detected: 0,
          dynamic_sql_count: 0, encrypted_count: 0, impacted_apps_count: 0, truncated: true,
        },
      })),
    })
    const wrapper = mount(CascadeChainPanel, { props: { rootKind: 'routine', rootId: 'r1' } })
    await flushPromises()
    const warn = wrapper.get('[data-testid="cascade-truncated-warning"]').text()
    expect(warn).toContain('120')
    expect(warn).not.toContain('max_nodes')
  })

  it('B11: localDateBoundToRFC3339 uses inclusive 23:59:59.999 local day end and formatLocalDateTimeLabel uses local time', () => {
    const start = localDateBoundToRFC3339('2026-12-17', false)
    const end = localDateBoundToRFC3339('2026-12-17', true)
    expect(start).toBe(new Date(2026, 11, 17, 0, 0, 0, 0).toISOString())
    expect(end).toBe(new Date(2026, 11, 17, 23, 59, 59, 999).toISOString())
    const sample = new Date(2026, 11, 17, 9, 5, 0)
    expect(formatLocalDateTimeLabel(sample)).toBe('2026-12-17 09:05')
  })

  it('B13: BaselineCreateModal subscribes before scan starts, ignores other scan_run_id, and accepts partial status', async () => {
    const listeners = new Map<string, (payload: unknown) => void>()
    const createSpy = vi.fn(async () => ({
      id: 'bl-1', server_id: 's1', database_id: 'd1', server_name: 'S1', engine: 'mssql' as const,
      database_name: 'ERP', label: 'ERP', category: 'pre_deploy' as const, notes: '',
      created_at: '2026-12-17T12:00:00Z', schema_hash: 'abc', content_hash: 'def', payload_bytes: 100,
      summary: { tables: 1, views: 0, columns: 1, foreign_keys: 0, routines: 0, triggers: 0, permissions: 0, role_memberships: 0, annotations: 0, uncompressed_bytes: 200 },
    }))
    const startScanSpy = vi.fn(async () => {
      // Simulate a fast scan emitting scan:done BEFORE startScanWithOptions even returns runId!
      const cb = listeners.get('scan:done')
      // Different scan_run_id on same server must be ignored
      cb?.({ scan_run_id: 'other-run', server_id: 's1', status: 'failed', error_message: 'unrelated' } as ScanDoneEvent)
      // Real run finishes partial with 1 DB
      cb?.({ scan_run_id: 'run-real', server_id: 's1', status: 'partial', db_count: 1, warnings: ['missing VIEW DEFINITION'] } as ScanDoneEvent)
      return 'run-real'
    })
    setApiOverride({
      ...createFallbackMockApi(),
      listServerDatabases: vi.fn(async () => [{ id: 'd1', server_id: 's1', name: 'ERP', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' }]),
      eventsOn: vi.fn((ev: string, cb: (p: unknown) => void) => {
        listeners.set(ev, cb)
        return () => listeners.delete(ev)
      }) as never,
      startScanWithOptions: startScanSpy,
      createDatabaseBaseline: createSpy,
    })

    const wrapper = mount(BaselineCreateModal, {
      props: { open: true, servers: [makeServer('s1', 'S1')], initialServerId: 's1', initialDatabaseId: 'd1' },
    })
    await flushPromises()
    await wrapper.get('input[value="rescan"]').setValue(true)
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(startScanSpy).toHaveBeenCalledTimes(1)
    expect(createSpy).toHaveBeenCalledTimes(1)
    expect(wrapper.emitted('created')).toHaveLength(1)
  })

  it('B16: ServerActivityCard marks zero-DML rows as unknown instead of inactive when usage metrics failed/off', async () => {
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [{ ...makeServer('s1', 'MySQL1'), engine: 'mysql' as const }]),
      getServerActivity: vi.fn(async () => ({
        stats: [], routine_captured_at: '', job_captured_at: '', routine_notes: [], job_notes: [],
        usage_captured_at: '2026-12-17T10:00:00Z',
        usage_notes: ['mysql_usage_perf_schema_off'],
        server_started_at: '2026-12-01 00:00:00',
        database_usage: [{
          id: 'u1', server_id: 's1', scope: 'database', database_name: 'ventas', schema_name: '', object_name: '',
          last_read_at: '', last_write_at: '', ddl_modified_at: '', created_at: '', read_ops: 0, write_ops: 0, stats_since: '', captured_at: '2026-12-17T10:00:00Z',
        }],
        table_usage: [],
      })),
    })
    const serversStore = useServersStore()
    serversStore.servers = [{ ...makeServer('s1', 'MySQL1'), engine: 'mysql' }]
    const wrapper = mount(ServerActivityCard, { props: { embedded: true } })
    await flushPromises()
    await wrapper.get('[data-testid="server-activity-tab-database"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="server-activity-usage-unknown-badge"]').exists()).toBe(true)
  })

  it('B18: DatabaseMatcherPanel displays truncation warning when terms or candidates are truncated', async () => {
    setApiOverride({
      ...createFallbackMockApi(),
      matchDatabasesByIdentifiers: vi.fn(async () => ({
        terms: ['t1'], candidates: [],
        terms_truncated: true, total_terms_input: 95, max_terms: 80,
        candidates_truncated: true, total_candidates: 75, max_candidates: 60,
      })),
    })
    const wrapper = mount(DatabaseMatcherPanel)
    await wrapper.get('[data-testid="db-matcher-input"]').setValue('t1')
    await wrapper.get('[data-testid="db-matcher-run-btn"]').trigger('click')
    await flushPromises()
    const warn = wrapper.get('[data-testid="matcher-truncated-warning"]').text()
    expect(warn).toContain('95')
    expect(warn).toContain('75')
  })

  it('D23: LogbookAskAIPanel isolates answers per DB scope and opens SQL against the answer scope', async () => {
    setApiOverride({
      ...createFallbackMockApi(),
      getAIConfig: vi.fn(async () => ({
        enabled: true, provider_id: 'openai', base_url: 'https://api.openai.com/v1', model: 'gpt-4o-mini', has_api_key: true,
      })),
      askAIAboutCatalog: vi.fn(async () => ({
        answer: 'Usa esta consulta:\n```sql\nSELECT TOP 5 * FROM dbo.Orders\n```',
        used: [], target_host: 'api.openai.com',
        privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: true },
        truncated: false,
      })),
    })
    const nodeA = { kind: 'database' as const, canonicalKey: 'db|s1|A', label: 'DB_A', serverId: 's1', serverName: 'S1', databaseId: 'dbA', databaseName: 'DB_A', objectId: '', schemaName: '', objectName: '', columnName: '' }
    const nodeB = { kind: 'database' as const, canonicalKey: 'db|s1|B', label: 'DB_B', serverId: 's1', serverName: 'S1', databaseId: 'dbB', databaseName: 'DB_B', objectId: '', schemaName: '', objectName: '', columnName: '' }

    const wrapper = mount(LogbookAskAIPanel, { props: { selected: nodeA } })
    await flushPromises()
    await wrapper.get('[data-testid="ask-ai-input"]').setValue('Consulta pedidos')
    await wrapper.get('[data-testid="ask-ai-submit-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="ask-ai-answer"]').exists()).toBe(true)

    // Switch to DB_B -> DB_A answer must NOT be shown under DB_B!
    await wrapper.setProps({ selected: nodeB })
    await flushPromises()
    expect(wrapper.find('[data-testid="ask-ai-answer"]').exists()).toBe(false)

    // Switch back to DB_A -> DB_A answer is preserved and opens against DB_A!
    await wrapper.setProps({ selected: nodeA })
    await flushPromises()
    const appStore = useAppStore()
    await wrapper.get('[data-testid="ask-ai-open-query-btn-1"]').trigger('click')
    expect(appStore.pendingQueryDraft?.databaseId).toBe('dbA')
  })

  it('D23: LogbookAskAIPanel preserves in-flight paid response when user edits question while waiting', async () => {
    let resolveAI!: (res: AskAIResult) => void
    setApiOverride({
      ...createFallbackMockApi(),
      getAIConfig: vi.fn(async () => ({
        enabled: true, provider_id: 'openai', base_url: 'https://api.openai.com/v1', model: 'gpt-4o-mini', has_api_key: true,
      })),
      askAIAboutCatalog: vi.fn(() => new Promise<AskAIResult>((r) => {
        resolveAI = r
      })),
    })
    const nodeA = { kind: 'database' as const, canonicalKey: 'db|s1|A', label: 'DB_A', serverId: 's1', serverName: 'S1', databaseId: 'dbA', databaseName: 'DB_A', objectId: '', schemaName: '', objectName: '', columnName: '' }
    const wrapper = mount(LogbookAskAIPanel, { props: { selected: nodeA } })
    await flushPromises()
    await wrapper.get('[data-testid="ask-ai-input"]').setValue('Pregunta original')
    await wrapper.get('[data-testid="ask-ai-submit-btn"]').trigger('click')
    await flushPromises()

    // User edits the question while request is still in-flight
    await wrapper.get('[data-testid="ask-ai-input"]').setValue('Pregunta editada')
    await flushPromises()

    resolveAI({
      answer: 'Respuesta pagada que no debe perderse',
      used: [], target_host: 'api.openai.com',
      privacy_summary: { row_data_included: false, secrets_redacted: true, hosts_anonymized: true },
      truncated: false,
    })
    await flushPromises()

    expect(wrapper.get('[data-testid="ask-ai-answer"]').text()).toContain('Respuesta pagada que no debe perderse')
    expect(wrapper.find('[data-testid="ask-ai-edited-hint"]').exists()).toBe(true)
  })

  it('B12: HistoryView waits for loadServers before consuming openBaselineCapture intent', async () => {
    let resolveServers!: (s: ServerView[]) => void
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(() => new Promise<ServerView[]>((r) => {
        resolveServers = r
      })),
      listServerDatabases: vi.fn(async () => [
        { id: 'db1', server_id: 's1', name: 'Ventas', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' },
      ]),
      listDatabaseBaselines: vi.fn(async () => []),
    })
    const appStore = useAppStore()
    appStore.openBaselineCapture({ serverId: 's1', databaseId: 'db1', databaseName: 'Ventas' })

    const wrapper = mount(HistoryView)
    await flushPromises()
    resolveServers([makeServer('s1', 'SRV1')])
    await flushPromises()

    expect(wrapper.find('[data-testid="baseline-create-modal"]').exists()).toBe(true)
    expect((wrapper.get('[data-testid="baseline-create-server"]').element as HTMLSelectElement).value).toBe('s1')
    expect((wrapper.get('[data-testid="baseline-create-database"]').element as HTMLSelectElement).value).toBe('db1')
    wrapper.unmount()
  })

  it('B14: HistoryView clears comparePreset after use so returning from Baselines does not re-run stale compare', async () => {
    const baseline: BaselineRecord = {
      id: 'bl-1',
      server_id: 's1',
      server_name: 'SRV1',
      engine: 'mssql',
      database_id: 'db1',
      database_name: 'Ventas',
      label: 'Base 1',
      category: 'manual',
      notes: '',
      created_at: '2026-12-10T10:00:00Z',
      schema_hash: 'abc',
      content_hash: 'def',
      payload_bytes: 100,
      summary: {
        tables: 1,
        views: 0,
        columns: 1,
        foreign_keys: 0,
        routines: 0,
        permissions: 0,
        role_memberships: 0,
        annotations: 0,
        uncompressed_bytes: 256,
      },
    }
    const emptyReport: DiffReport = {
      left: { kind: 'baseline', id: 'bl-1', label: 'Base 1', server_name: 'SRV1', engine: 'mssql', database_name: 'Ventas', captured_at: '2026-12-10T10:00:00Z', schema_hash: 'abc' },
      right: { kind: 'current_db', id: 'db1', label: 'Actual', server_name: 'SRV1', engine: 'mssql', database_name: 'Ventas', captured_at: '2026-12-17T10:00:00Z', schema_hash: 'abc' },
      options: { ignore_whitespace: true, ignore_comments: true, ignore_schema: false, normalize_self_db_name: false, include_permissions: true },
      generated_at: '2026-12-17T10:00:00Z',
      summary: {
        total_changes: 0, breaking_count: 0, warning_count: 0, info_count: 0,
        objects_added: 0, objects_removed: 0, objects_modified: 0, objects_unchanged: 1,
        columns_added: 0, columns_removed: 0, columns_modified: 0,
        foreign_keys_added: 0, foreign_keys_removed: 0,
        routines_added: 0, routines_removed: 0, routines_modified: 0, routines_unchanged: 0,
        permissions_added: 0, permissions_removed: 0, permissions_modified: 0,
        memberships_added: 0, memberships_removed: 0,
        same_schema_hash: true, cross_database: false, cross_engine: false,
      },
      objects: [],
      foreign_keys: [],
      routines: [],
      permissions: [],
      role_memberships: [],
      notes: [],
    }
    const compareSpy = vi.fn(async () => emptyReport)
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [makeServer('s1', 'SRV1')]),
      listServerDatabases: vi.fn(async () => [
        { id: 'db1', server_id: 's1', name: 'Ventas', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' },
      ]),
      listDatabaseBaselines: vi.fn(async () => [baseline]),
      compareDatabaseStates: compareSpy,
    })

    const wrapper = mount(HistoryView)
    await flushPromises()
    await wrapper.get('[data-testid="baseline-compare-current-bl-1"]').trigger('click')
    await flushPromises()
    expect(compareSpy).toHaveBeenCalledTimes(1)

    await wrapper.get('[data-testid="history-mode-baselines"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="history-mode-compare"]').trigger('click')
    await flushPromises()
    expect(compareSpy).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('D24: QueriesView runner reacts immediately when serversStore updates audit status without bumping catalogVersion', async () => {
    const amberSrv = makeServer('s1', 'SRV1', 'amber')
    const savedQuery: SavedQueryRecord = {
      id: 'q1',
      title: 'Consulta pedidos',
      description: '',
      sql_text: 'SELECT 1',
      server_id: 's1',
      database_id: 'db1',
      database_name: 'Ventas',
      group_name: '',
      recommended_account: '',
      related_routine_id: '',
      tags: [],
      is_favorite: false,
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    }
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: vi.fn(async () => [amberSrv]),
      listSavedQueries: vi.fn(async () => [savedQuery]),
      listCatalogBookmarks: vi.fn(async () => []),
    })
    const serversStore = useServersStore()
    const wrapper = mount(QueriesView)
    await flushPromises()

    // Open runner modal by clicking the saved query title
    const titleBtn = wrapper.findAll('button').find((b) => b.text().includes('Consulta pedidos'))
    expect(titleBtn).toBeTruthy()
    await titleBtn!.trigger('click')
    await flushPromises()

    const execBtn = wrapper.get('[data-testid="query-execute-btn"]')
    expect((execBtn.element as HTMLButtonElement).disabled).toBe(true)

    // Simulate audit turning green in ServersView (updates serversStore.servers without catalogVersion bump)
    serversStore.servers = [makeServer('s1', 'SRV1', 'green')]
    await flushPromises()
    expect((execBtn.element as HTMLButtonElement).disabled).toBe(false)
    wrapper.unmount()
  })

  it('D25: ScanOptionsModal discards late ListDatabases response from previous server', async () => {
    let resolveA!: (dbs: DatabaseRecord[]) => void
    const listSpy = vi.fn((srvId: string) => {
      if (srvId === 'sA') {
        return new Promise<DatabaseRecord[]>((r) => {
          resolveA = r
        })
      }
      return Promise.resolve([
        { id: 'dbB', server_id: 'sB', name: 'OnlyServerB', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' },
      ])
    })
    setApiOverride({ ...createFallbackMockApi(), listServerDatabases: listSpy })

    const wrapper = mount(ScanOptionsModal, {
      props: { open: true, server: makeServer('sA', 'ServerA'), ephemeralPassword: '' },
    })
    await flushPromises()
    await wrapper.setProps({ server: makeServer('sB', 'ServerB') })
    await flushPromises()

    // Now resolve Server A's stale response AFTER Server B already loaded!
    resolveA([
      { id: 'dbA', server_id: 'sA', name: 'StaleServerA', state: 'ONLINE', accessible: true, owner: '', collation: '', size_mb: 1, metadata_json: '', last_seen_at: '' },
    ])
    await flushPromises()

    await wrapper.get('input[value="selected"]').setValue(true)
    await flushPromises()
    expect(wrapper.text()).toContain('OnlyServerB')
    expect(wrapper.text()).not.toContain('StaleServerA')
  })
})
