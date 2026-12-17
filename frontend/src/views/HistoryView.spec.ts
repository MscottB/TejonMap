import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import HistoryView from './HistoryView.vue'
import { resetI18nForTests } from '../i18n'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
  type BaselineDetail,
  type BaselineRecord,
  type DatabaseRecord,
  type ServerView,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function makeSampleDetail(): BaselineDetail {
  const baseline: BaselineRecord = {
    id: 'bl-1',
    server_id: 'srv-1',
    database_id: 'db-1',
    server_name: 'PROD-SQL',
    engine: 'mssql',
    database_name: 'SalesDB',
    label: 'Pre-deploy v4.2',
    category: 'pre_deploy',
    notes: 'Ticket CHG-900',
    created_at: '2026-12-11T14:30:00Z',
    schema_hash: 'abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890',
    content_hash: '1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef',
    payload_bytes: 2048,
    summary: {
      tables: 1,
      views: 0,
      columns: 2,
      foreign_keys: 1,
      routines: 1,
      permissions: 1,
      role_memberships: 1,
      annotations: 1,
      uncompressed_bytes: 8192,
    },
  }
  return {
    baseline,
    payload: {
      schema_version: 1,
      captured_at: baseline.created_at,
      server_name: 'PROD-SQL',
      engine: 'mssql',
      database_name: 'SalesDB',
      size_mb: 120,
      objects: [
        {
          schema_name: 'dbo',
          name: 'Orders',
          object_type: 'table',
          row_estimate: 5000,
          description: 'Customer orders',
          columns: [
            { ordinal_pos: 1, name: 'OrderID', data_type: 'bigint', is_nullable: false, is_pk: true },
            { ordinal_pos: 2, name: 'CustomerID', data_type: 'int', is_nullable: false, is_pk: false },
          ],
        },
      ],
      foreign_keys: [
        {
          constraint_name: 'FK_Orders_Customers',
          src_schema: 'dbo',
          src_table: 'Orders',
          src_column: 'CustomerID',
          dst_schema: 'dbo',
          dst_table: 'Customers',
          dst_column: 'CustomerID',
        },
      ],
      routines: [
        {
          schema_name: 'dbo',
          name: 'usp_GetOrders',
          routine_type: 'procedure',
          signature: '@CustomerID int',
          definition: 'CREATE PROCEDURE dbo.usp_GetOrders AS SELECT OrderID FROM dbo.Orders;',
        },
      ],
      permissions: [
        {
          principal_name: 'app_sales',
          principal_type: 'SQL_USER',
          scope_type: 'OBJECT',
          object_name: 'dbo.Orders',
          permission_name: 'SELECT',
          state: 'GRANT',
        },
      ],
      role_memberships: [
        { member_name: 'app_sales', role_name: 'db_datareader', scope: 'database' },
      ],
      annotations: [
        {
          target_kind: 'object',
          target_key: 'srv-1/SalesDB/dbo.Orders',
          relative_key: 'SalesDB/dbo.Orders',
          notes: 'Frozen business rule: never hard-delete orders.',
          source: 'human',
        },
      ],
    },
  }
}

describe('HistoryView', () => {
  const sampleServer: ServerView = {
    id: 'srv-1',
    name: 'PROD-SQL',
    engine: 'mssql',
    engine_version: '16.0',
    engine_major_version: 16,
    engine_edition: 'Enterprise',
    host: '10.0.0.10',
    port: 1433,
    instance_name: '',
    default_db: 'SalesDB',
    auth_mode: 'sql',
    username: 'tejonmap_ro',
    tls_mode: 'true',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    last_audit_status: 'green',
    last_audit_json: '',
    last_scanned_at: '2026-12-11T14:00:00Z',
    database_count: 1,
    scanning: false,
  }
  const sampleDb: DatabaseRecord = {
    id: 'db-1',
    server_id: 'srv-1',
    name: 'SalesDB',
    state: 'ONLINE',
    accessible: true,
    owner: 'sa',
    collation: 'SQL_Latin1_General_CP1_CI_AS',
    size_mb: 120,
    metadata_json: '{}',
    last_seen_at: '2026-12-11T14:00:00Z',
  }

  beforeEach(() => {
    resetI18nForTests()
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
    resetI18nForTests()
  })

  it('creates, filters, inspects (all 4 tabs), edits metadata, and deletes baselines', async () => {
    const sample = makeSampleDetail()
    let stored: BaselineDetail[] = [sample]

    const base = createFallbackMockApi()
    const createSpy = vi.fn(async (req) => {
      const created: BaselineRecord = {
        ...sample.baseline,
        id: 'bl-2',
        label: req.label,
        category: req.category,
        notes: req.notes,
      }
      stored = [{ baseline: created, payload: sample.payload }, ...stored]
      return created
    })
    const updateSpy = vi.fn(async (req) => {
      stored = stored.map((item) =>
        item.baseline.id === req.id
          ? {
              ...item,
              baseline: { ...item.baseline, label: req.label, category: req.category, notes: req.notes },
            }
          : item
      )
      return stored.find((i) => i.baseline.id === req.id)!.baseline
    })
    const deleteSpy = vi.fn(async (id: string) => {
      stored = stored.filter((i) => i.baseline.id !== id)
    })

    setApiOverride({
      ...base,
      listServers: async () => [sampleServer],
      listServerDatabases: async () => [sampleDb],
      listDatabaseBaselines: async (filter) =>
        stored
          .map((s) => s.baseline)
          .filter((b) => {
            if (filter.category && b.category !== filter.category) return false
            if (filter.search && !b.label.toLowerCase().includes(filter.search.toLowerCase())) return false
            return true
          }),
      getDatabaseBaseline: async (id) => stored.find((s) => s.baseline.id === id)!,
      createDatabaseBaseline: createSpy,
      updateDatabaseBaselineMeta: updateSpy,
      deleteDatabaseBaseline: deleteSpy,
    })

    const wrapper = mount(HistoryView)
    await flushPromises()

    expect(wrapper.find('[data-testid="baseline-card-bl-1"]').exists()).toBe(true)

    // Create new baseline from modal
    await wrapper.find('[data-testid="new-baseline-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="baseline-create-label"]').setValue('Auditoría Q4')
    await wrapper.find('[data-testid="baseline-create-category"]').setValue('audit')
    await wrapper.find('[data-testid="baseline-create-notes"]').setValue('Cierre anual')
    await wrapper.find('[data-testid="baseline-create-modal"] form').trigger('submit')
    await flushPromises()

    expect(createSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        server_id: 'srv-1',
        database_id: 'db-1',
        label: 'Auditoría Q4',
        category: 'audit',
        notes: 'Cierre anual',
        include_annotations: true,
      })
    )
    expect(wrapper.find('[data-testid="baseline-card-bl-2"]').exists()).toBe(true)

    // Filter by category
    await wrapper.find('[data-testid="history-filter-category"]').setValue('audit')
    await flushPromises()
    expect(wrapper.find('[data-testid="baseline-card-bl-2"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="baseline-card-bl-1"]').exists()).toBe(false)

    // Reset filter and inspect bl-1 across all 4 tabs
    await wrapper.find('[data-testid="history-filter-category"]').setValue('')
    await flushPromises()
    await wrapper.find('[data-testid="baseline-inspect-bl-1"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="baseline-historical-banner"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('dbo.Orders')
    expect(wrapper.text()).toContain('FK_Orders_Customers')

    await wrapper.find('[data-testid="inspector-tab-routines"]').trigger('click')
    expect(wrapper.text()).toContain('CREATE PROCEDURE dbo.usp_GetOrders')

    await wrapper.find('[data-testid="inspector-tab-permissions"]').trigger('click')
    expect(wrapper.text()).toContain('app_sales')
    expect(wrapper.text()).toContain('db_datareader')

    await wrapper.find('[data-testid="inspector-tab-notes"]').trigger('click')
    expect(wrapper.text()).toContain('Ticket CHG-900')
    expect(wrapper.text()).toContain('Frozen business rule: never hard-delete orders.')

    // Return to list, edit metadata only, then delete
    await wrapper.find('[data-testid="baseline-inspector-back"]').trigger('click')
    await flushPromises()

    await wrapper.find('[data-testid="baseline-edit-bl-1"]').trigger('click')
    await wrapper.find('[data-testid="baseline-edit-label"]').setValue('Pre-deploy v4.2 (aprobada)')
    await wrapper.find('[data-testid="baseline-edit-modal"] form').trigger('submit')
    await flushPromises()
    expect(updateSpy).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'bl-1', label: 'Pre-deploy v4.2 (aprobada)' })
    )

    await wrapper.find('[data-testid="baseline-delete-bl-1"]').trigger('click')
    await wrapper.find('[data-testid="confirm-delete-baseline-btn"]').trigger('click')
    await flushPromises()
    expect(deleteSpy).toHaveBeenCalledWith('bl-1')
    expect(wrapper.find('[data-testid="baseline-card-bl-1"]').exists()).toBe(false)
  })

  it('auto-opens BaselineCreateModal pre-filled when triggered via appStore.openBaselineCapture', async () => {
    const base = createFallbackMockApi()
    setApiOverride({
      ...base,
      listServers: async () => [sampleServer],
      listServerDatabases: async () => [sampleDb],
      listDatabaseBaselines: async () => [],
    })

    const appStore = useAppStore()
    appStore.openBaselineCapture({ serverId: 'srv-1', databaseId: 'db-1', databaseName: 'SalesDB' })
    expect(appStore.activeTab).toBe('history')

    const wrapper = mount(HistoryView)
    await flushPromises()

    expect(wrapper.find('[data-testid="baseline-create-modal"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="baseline-create-server"]').element as HTMLSelectElement).value).toBe('srv-1')
    expect((wrapper.find('[data-testid="baseline-create-database"]').element as HTMLSelectElement).value).toBe('db-1')
  })

  it('compares a baseline against current DB, filters breaking changes, and renders SQL routine diff & cross-DB mode', async () => {
    const sample = makeSampleDetail()
    const base = createFallbackMockApi()
    const compareSpy = vi.fn(async (req) => ({
      left: {
        kind: req.left_kind,
        id: req.left_id,
        label: 'Pre-deploy v4.2',
        server_name: 'PROD-SQL',
        engine: 'mssql',
        database_name: 'SalesDB',
        captured_at: '2026-12-11T14:30:00Z',
        schema_hash: 'aaaa',
      },
      right: {
        kind: req.right_kind,
        id: req.right_id,
        label: '',
        server_name: 'PROD-SQL',
        engine: 'mssql',
        database_name: req.left_kind === 'current_db' ? 'SalesDB_PROD' : 'SalesDB',
        captured_at: '2026-12-11T15:00:00Z',
        schema_hash: 'bbbb',
      },
      options: req.options,
      generated_at: '2026-12-11T15:01:00Z',
      summary: {
        total_changes: 3,
        breaking_count: 1,
        warning_count: 1,
        info_count: 1,
        objects_added: 0,
        objects_removed: 0,
        objects_modified: 1,
        objects_unchanged: 0,
        columns_added: 0,
        columns_removed: 1,
        columns_modified: 0,
        foreign_keys_added: 0,
        foreign_keys_removed: 0,
        routines_added: 0,
        routines_removed: 0,
        routines_modified: 1,
        routines_unchanged: 0,
        permissions_added: 1,
        permissions_removed: 0,
        permissions_modified: 0,
        memberships_added: 0,
        memberships_removed: 0,
        same_schema_hash: false,
        cross_database: req.left_kind === 'current_db',
        cross_engine: false,
      },
      objects: [
        {
          key: 'dbo.Orders',
          schema_name: 'dbo',
          name: 'Orders',
          object_type: 'table',
          change: 'modified',
          severity: 'breaking',
          reasons: ['columns_changed'],
          before_col_count: 2,
          after_col_count: 1,
          column_diffs: [
            {
              column_name: 'LegacyCode',
              change: 'removed',
              severity: 'breaking',
              reasons: ['column_removed'],
              before: { ordinal_pos: 2, name: 'LegacyCode', data_type: 'varchar(20)', is_nullable: true, is_pk: false },
            },
          ],
        },
      ],
      foreign_keys: [],
      routines: [
        {
          key: 'dbo.usp_GetOrders',
          schema_name: 'dbo',
          name: 'usp_GetOrders',
          routine_type: 'procedure',
          change: 'modified',
          severity: 'warning',
          reasons: ['definition_changed'],
          added_lines: 1,
          removed_lines: 1,
          hunks: [
            { kind: 'remove', old_line: 2, new_line: 0, text: 'SELECT OrderID FROM dbo.Orders;' },
            { kind: 'add', old_line: 0, new_line: 2, text: 'SELECT OrderID, Status FROM dbo.Orders;' },
          ],
        },
      ],
      permissions: [
        {
          principal_name: 'bi_reader',
          principal_type: 'SQL_USER',
          scope_type: 'OBJECT',
          object_name: 'dbo.Orders',
          permission_name: 'SELECT',
          state_after: 'GRANT',
          change: 'added',
          severity: 'info',
        },
      ],
      role_memberships: [],
      notes: [],
      impacted_apps: [
        {
          id: 'app-checkout',
          name: 'Checkout API',
          kind: 'service',
          criticality: 'critical',
          match_scope: 'direct',
          matched_assets: ['dbo.Orders'],
          breaking_hits: 1,
          warning_hits: 1,
          info_hits: 0,
        },
      ],
    }))

    setApiOverride({
      ...base,
      listServers: async () => [sampleServer],
      listServerDatabases: async () => [sampleDb],
      listDatabaseBaselines: async () => [sample.baseline],
      compareDatabaseStates: compareSpy,
    })

    const wrapper = mount(HistoryView)
    await flushPromises()

    // Click "Compare with current" on baseline card bl-1
    await wrapper.find('[data-testid="baseline-compare-current-bl-1"]').trigger('click')
    await flushPromises()

    expect(compareSpy).toHaveBeenCalledWith(
      expect.objectContaining({ left_kind: 'baseline', left_id: 'bl-1', right_kind: 'current_db', right_id: 'db-1' })
    )
    expect(wrapper.find('[data-testid="baseline-diff-report"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="kpi-breaking"]').text()).toContain('1')
    expect(wrapper.text()).toContain('LegacyCode')

    // Impacted applications card is shown and clickable
    const navStore = useAppStore()
    expect(wrapper.find('[data-testid="diff-impacted-apps"]').text()).toContain('Checkout API')
    await wrapper.find('[data-testid="diff-impacted-app-app-checkout"]').trigger('click')
    expect(navStore.activeTab).toBe('applications')
    expect(navStore.pendingApplicationId).toBe('app-checkout')
    navStore.setActiveTab('history')

    // Switch to Routines tab and check line-by-line SQL diff
    await wrapper.find('[data-testid="diff-tab-routines"]').trigger('click')
    expect(wrapper.find('[data-testid="routine-sql-diff"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('SELECT OrderID, Status FROM dbo.Orders;')

    // Switch to Permissions tab
    await wrapper.find('[data-testid="diff-tab-permissions"]').trigger('click')
    expect(wrapper.text()).toContain('bi_reader')

    // Activate Cross-DB preset and re-run
    await wrapper.find('[data-testid="compare-cross-db-preset"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="compare-run-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="diff-cross-db-badge"]').exists()).toBe(true)

    // Export Markdown & send anonymized diff to AI Context Builder
    const formatSpy = vi.fn(async () => '# Anonymized AI Diff\n0 data rows')
    const saveFileSpy = vi.fn(async () => 'C:/Exports/tejonmap-diff.md')
    setApiOverride({
      ...base,
      listServers: async () => [sampleServer],
      listServerDatabases: async () => [sampleDb],
      listDatabaseBaselines: async () => [sample.baseline],
      compareDatabaseStates: compareSpy,
      formatDiffReport: formatSpy,
      saveTextExportFile: saveFileSpy,
    })

    await wrapper.find('[data-testid="diff-export-md"]').trigger('click')
    await flushPromises()
    expect(formatSpy).toHaveBeenCalledWith(expect.objectContaining({ format: 'markdown' }))
    expect(saveFileSpy).toHaveBeenCalled()

    const appStore = useAppStore()
    const basket = useContextBasketStore()
    await wrapper.find('[data-testid="diff-send-ai-btn"]').trigger('click')
    await flushPromises()
    expect(formatSpy).toHaveBeenCalledWith(expect.objectContaining({ format: 'ai_markdown', redact_hosts: true }))
    expect(basket.attachedDiffContext?.markdown).toContain('0 data rows')
    expect(appStore.activeTab).toBe('context')
  })

  it('filters baselines by date range and quick presets while keeping compare dropdown complete', async () => {
    const sample = makeSampleDetail()
    const older: BaselineRecord = {
      ...sample.baseline,
      id: 'bl-old',
      label: 'Q3 Snapshot',
      created_at: '2026-09-15T10:00:00Z',
    }
    const listSpy = vi.fn(async (filter: { created_from?: string; created_to?: string }) => {
      return [sample.baseline, older].filter((b) => {
        const ts = new Date(b.created_at).getTime()
        if (filter.created_from && ts < new Date(filter.created_from).getTime()) return false
        if (filter.created_to && ts > new Date(filter.created_to).getTime()) return false
        return true
      })
    })
    setApiOverride({
      ...createFallbackMockApi(),
      listServers: async () => [sampleServer],
      listServerDatabases: async () => [sampleDb],
      listDatabaseBaselines: listSpy,
    })

    const wrapper = mount(HistoryView)
    await flushPromises()
    expect(wrapper.findAll('[data-testid^="baseline-card-"]')).toHaveLength(2)

    await wrapper.get('[data-testid="history-filter-date-from"]').setValue('2026-12-01')
    await wrapper.get('[data-testid="history-filter-date-to"]').setValue('2026-12-31')
    await flushPromises()

    expect(listSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({
        created_from: new Date(2026, 11, 1, 0, 0, 0, 0).toISOString(),
        created_to: new Date(2026, 11, 31, 23, 59, 59, 999).toISOString(),
      })
    )
    expect(wrapper.findAll('[data-testid^="baseline-card-"]')).toHaveLength(1)

    // Switch to compare mode -> full unfiltered baselines remain selectable
    await wrapper.get('[data-testid="history-mode-compare"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('Q3 Snapshot')

    // Back to baselines and test 7d preset + toggle off
    await wrapper.get('[data-testid="history-mode-baselines"]').trigger('click')
    await wrapper.get('[data-testid="history-preset-7d"]').trigger('click')
    await flushPromises()
    expect(listSpy).toHaveBeenLastCalledWith(
      expect.objectContaining({
        created_from: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$/),
      })
    )

    await wrapper.get('[data-testid="history-clear-filters"]').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('[data-testid^="baseline-card-"]')).toHaveLength(2)
  })
})
