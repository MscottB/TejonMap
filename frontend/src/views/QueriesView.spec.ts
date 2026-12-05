import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import QueriesView from './QueriesView.vue'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
  type DatabaseRecord,
  type ReadOnlyQueryResult,
  type SavedQueryRecord,
  type ServerView,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

const serverFixture: ServerView = {
  id: 'srv-sql',
  name: 'ParkingSQL',
  engine: 'mssql',
  engine_version: '16.0.4325.4',
  engine_major_version: 16,
  engine_edition: 'Express Edition',
  host: 'localhost',
  port: 14333,
  instance_name: '',
  default_db: 'GSYS_Estacionamientos',
  auth_mode: 'sql',
  username: 'tejonmap_ro',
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
}

const dbFixture: DatabaseRecord = {
  id: 'db-park',
  server_id: 'srv-sql',
  name: 'GSYS_Estacionamientos',
  state: 'ONLINE',
  accessible: true,
  owner: 'sa',
  collation: 'Modern_Spanish_CI_AS',
  size_mb: 120,
  metadata_json: '{}',
  last_seen_at: '2026-12-01T00:00:00Z',
}

const savedQueryFixture: SavedQueryRecord = {
  id: 'sq-1',
  server_id: 'srv-sql',
  database_id: 'db-park',
  database_name: 'GSYS_Estacionamientos',
  title: 'Tickets vigentes',
  description: 'Lista ultimos tickets activos',
  sql_text: 'SELECT TOP 10 ticket_id, patente, monto FROM dbo.Tickets',
  group_name: 'Cobros',
  tags: ['ejemplo', 'cierre'],
  is_favorite: true,
  related_routine_id: '',
  recommended_account: 'tejonmap_ro',
  created_at: '2026-12-01T00:00:00Z',
  updated_at: '2026-12-01T00:00:00Z',
}

const execResultFixture: ReadOnlyQueryResult = {
  columns: ['ticket_id', 'patente', 'monto'],
  rows: [
    [101, 'ABCD12', 2500],
    [102, 'WXYZ99', 5000],
  ],
  row_count: 2,
  truncated: false,
  max_rows: 500,
  duration_ms: 14,
  database: 'GSYS_Estacionamientos',
}

function makeMockApi(overrides: Partial<TejonApi> = {}): TejonApi {
  return {
    ...createFallbackMockApi(),
    getAppStatus: vi.fn().mockResolvedValue({
      disclaimer_accepted: true,
      disclaimer_accepted_at: '2026-12-01T00:00:00Z',
      passphrase_enabled: false,
      vault_unlocked: true,
    }),
    listServers: vi.fn().mockResolvedValue([serverFixture]),
    listServerDatabases: vi.fn().mockResolvedValue([dbFixture]),
    listSavedQueries: vi.fn().mockResolvedValue([savedQueryFixture]),
    saveSavedQuery: vi.fn().mockImplementation(async (rec: SavedQueryRecord) => ({
      ...rec,
      id: rec.id || 'sq-new',
    })),
    deleteSavedQuery: vi.fn().mockResolvedValue(undefined),
    executeReadOnlyQuery: vi.fn().mockResolvedValue(execResultFixture),
    exportSavedQueriesJSON: vi.fn().mockResolvedValue(JSON.stringify({ version: 'tejonmap-queries-v1', queries: [savedQueryFixture] })),
    importSavedQueriesJSON: vi.fn().mockResolvedValue([
      { ...savedQueryFixture, id: 'sq-imported', title: 'Importada RO' },
    ]),
    saveTextExportFile: vi.fn().mockResolvedValue('C:/exports/tickets.csv'),
    ...overrides,
  }
}

describe('QueriesView (full-width scalable library & modals)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
    vi.restoreAllMocks()
  })

  it('filters full-width library, switches table/cards views, and paginates > 25 queries', async () => {
    const manyQueries: SavedQueryRecord[] = Array.from({ length: 28 }, (_, idx) => ({
      ...savedQueryFixture,
      id: `sq-${idx + 1}`,
      title: `Consulta RO #${idx + 1}`,
      group_name: idx < 5 ? 'Cobros' : 'Auditoría',
      is_favorite: idx === 0,
    }))

    setApiOverride(makeMockApi({ listSavedQueries: vi.fn().mockResolvedValue(manyQueries) }))
    const wrapper = mount(QueriesView)
    await flushPromises()

    expect(wrapper.find('[data-testid="saved-query-item-sq-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="saved-query-item-sq-26"]').exists()).toBe(false)

    // Page 2 reveals items 26..28
    await wrapper.find('[data-testid="queries-next-page"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="saved-query-item-sq-26"]').exists()).toBe(true)

    // Filter by group pill & favorites & view switch
    await wrapper.find('[data-testid="query-pill-Cobros"]').trigger('click')
    expect(wrapper.find('[data-testid="saved-query-item-sq-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="saved-query-item-sq-26"]').exists()).toBe(false)

    await wrapper.find('[data-testid="query-favorites-filter"]').setValue(true)
    expect(wrapper.text()).toContain('Mostrando 1 de 28')

    await wrapper.find('[data-testid="query-view-cards"]').trigger('click')
    await wrapper.find('[data-testid="query-view-table"]').trigger('click')
    await wrapper.find('[data-testid="queries-clear-filters"]').trigger('click')
    await wrapper.find('[data-testid="query-search-input"]').setValue('#27')
    expect(wrapper.find('[data-testid="saved-query-item-sq-27"]').exists()).toBe(true)
  })

  it('opens QueryRunnerModal on Run without auto-executing, enforces explicit Run, cancels active runs, guards SQL draft edits vs export, and streams exports', async () => {
    let resolveExport!: (val: { export_id: string; file_path: string; format: string; row_count: number; duration_ms: number; database: string; cancelled: boolean }) => void
    const exportReadOnlyQueryToFile = vi
      .fn()
      .mockResolvedValueOnce({
        export_id: 'exp-1',
        file_path: 'C:/exports/tickets_full.csv',
        format: 'csv',
        row_count: 1250,
        duration_ms: 42,
        database: 'GSYS_Estacionamientos',
        cancelled: false,
      })
      .mockImplementationOnce(
        () =>
          new Promise((r) => {
            resolveExport = r
          })
      )
    const cancelQueryExport = vi.fn().mockResolvedValue(undefined)
    const cancelReadOnlyQuery = vi.fn().mockResolvedValue(undefined)
    let rejectPendingRun!: (err: Error) => void
    const executeReadOnlyQuery = vi
      .fn()
      .mockResolvedValueOnce(execResultFixture)
      .mockImplementationOnce(
        () =>
          new Promise((_, rej) => {
            rejectPendingRun = rej
          })
      )
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    setApiOverride(makeMockApi({ exportReadOnlyQueryToFile, cancelQueryExport, cancelReadOnlyQuery, executeReadOnlyQuery }))
    const basket = useContextBasketStore()
    const wrapper = mount(QueriesView)
    await flushPromises()

    // Clicking Run opens runner modal WITHOUT auto-executing; shows audit badge + live-data notice
    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-runner-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="runner-audit-badge"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="runner-live-data-warning"]').exists()).toBe(true)
    expect(executeReadOnlyQuery).not.toHaveBeenCalled()

    // Explicit click on Execute triggers run
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()
    expect(executeReadOnlyQuery).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="query-results-panel"]').text()).toContain('ABCD12')

    // Editing SQL draft disables file export until re-run
    await wrapper.find('[data-testid="runner-toggle-sql"]').trigger('click')
    await wrapper.find('[data-testid="runner-sql-textarea"]').setValue('SELECT 999 AS changed')
    await flushPromises()
    expect(
      (wrapper.find('[data-testid="results-save-csv"]').element as HTMLButtonElement).disabled
    ).toBe(true)
    // Restore executed SQL to re-enable export
    await wrapper.find('[data-testid="runner-sql-textarea"]').setValue(savedQueryFixture.sql_text)
    await flushPromises()
    expect(
      (wrapper.find('[data-testid="results-save-csv"]').element as HTMLButtonElement).disabled
    ).toBe(false)

    // Uncheck 'patente' column -> excluded from rendered table & passed to streaming export
    await wrapper.find('[data-testid="result-col-checkbox-patente"]').setValue(false)
    await flushPromises()
    const panelText = wrapper.find('[data-testid="query-results-panel"]').text()
    expect(panelText).not.toContain('ABCD12')
    expect(panelText).toContain('2500')

    await wrapper.find('[data-testid="results-save-csv"]').trigger('click')
    await flushPromises()
    expect(exportReadOnlyQueryToFile).toHaveBeenCalledWith(
      expect.objectContaining({
        server_id: 'srv-sql',
        database_name: 'GSYS_Estacionamientos',
        format: 'csv',
        selected_columns: ['ticket_id', 'monto'],
      })
    )
    expect(wrapper.find('[data-testid="query-results-panel"]').text()).toContain('1250 fila(s) exportadas')

    // Second export starts streaming & Cancel button calls cancelQueryExport
    await wrapper.find('[data-testid="results-save-json"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="results-export-progress"]').exists()).toBe(true)
    await wrapper.find('[data-testid="results-export-cancel-btn"]').trigger('click')
    expect(cancelQueryExport).toHaveBeenCalledTimes(1)
    resolveExport({
      export_id: 'exp-2',
      file_path: '',
      format: 'json',
      row_count: 500,
      duration_ms: 10,
      database: 'GSYS_Estacionamientos',
      cancelled: true,
    })
    await flushPromises()
    expect(wrapper.find('[data-testid="query-results-panel"]').text()).toContain('Exportación cancelada')

    await wrapper.find('[data-testid="results-copy-json"]').trigger('click')
    await flushPromises()
    expect(JSON.parse(String(writeText.mock.calls[0]?.[0] ?? '[]'))).toEqual([
      { ticket_id: 101, monto: 2500 },
      { ticket_id: 102, monto: 5000 },
    ])

    await wrapper.find('[data-testid="runner-add-basket-btn"]').trigger('click')
    expect(basket.savedQueryIds).toEqual(['sq-1'])

    // Second Run stays cancellable in-flight
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-execute-cancel-btn"]').exists()).toBe(true)
    await wrapper.find('[data-testid="query-execute-cancel-btn"]').trigger('click')
    expect(cancelReadOnlyQuery).toHaveBeenCalledTimes(1)
    rejectPendingRun(new Error('cancelled'))
    await flushPromises()
  })

  it('blocks live execution inside QueryRunnerModal when server audit is amber or none', async () => {
    const amberSrv: ServerView = { ...serverFixture, last_audit_status: 'amber', ro_override_allowed: true }
    const executeReadOnlyQuery = vi.fn()
    setApiOverride(makeMockApi({ listServers: vi.fn().mockResolvedValue([amberSrv]), executeReadOnlyQuery }))
    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="runner-audit-block-banner"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="query-execute-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect(executeReadOnlyQuery).not.toHaveBeenCalled()
  })

  it('creates and edits queries in QueryFormModal', async () => {
    const saveSavedQuery = vi.fn().mockImplementation(async (rec: SavedQueryRecord) => ({
      ...rec,
      id: rec.id || 'sq-created',
    }))
    setApiOverride(makeMockApi({ saveSavedQuery }))
    const wrapper = mount(QueriesView)
    await flushPromises()

    // Create new query via modal
    await wrapper.find('[data-testid="query-new-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-form-modal"]').exists()).toBe(true)

    await wrapper.find('[data-testid="query-title-input"]').setValue('Saldos diarios')
    await wrapper.find('[data-testid="query-group-input"]').setValue('Auditoría')
    await wrapper.find('[data-testid="query-tags-input"]').setValue('ejemplo, diario')
    await wrapper.find('[data-testid="query-sql-input"]').setValue('SELECT COUNT(*) AS n FROM dbo.Tickets')
    await wrapper.find('[data-testid="query-form-modal"] form').trigger('submit')
    await flushPromises()

    expect(saveSavedQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        title: 'Saldos diarios',
        group_name: 'Auditoría',
        tags: ['ejemplo', 'diario'],
      })
    )
    expect(wrapper.find('[data-testid="query-form-modal"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('Saldos diarios')

    // Edit existing query via row edit button
    await wrapper.find('[data-testid="query-edit-btn-sq-1"]').trigger('click')
    await flushPromises()
    expect((wrapper.find('[data-testid="query-title-input"]').element as HTMLInputElement).value).toBe('Tickets vigentes')
    await wrapper.find('[data-testid="query-title-input"]').setValue('Tickets actualizados')
    await wrapper.find('[data-testid="query-form-modal"] form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('Tickets actualizados')
  })

  it('handles row popup menu actions (copy SQL, duplicate, add basket, confirmed delete) and import modal', async () => {
    const deleteSavedQuery = vi.fn().mockResolvedValue(undefined)
    const importedRec = { ...savedQueryFixture, id: 'sq-imp', title: 'Consulta Importada' }
    const listSavedQueries = vi
      .fn()
      .mockResolvedValueOnce([savedQueryFixture])
      .mockResolvedValue([savedQueryFixture, importedRec])
    const importSavedQueriesJSON = vi.fn().mockResolvedValue([importedRec])
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    setApiOverride(makeMockApi({ deleteSavedQuery, listSavedQueries, importSavedQueriesJSON }))
    const basket = useContextBasketStore()
    const wrapper = mount(QueriesView)
    await flushPromises()

    // Copy SQL from popup menu
    await wrapper.find('[data-testid="query-menu-btn-sq-1"]').trigger('click')
    await wrapper.find('[data-testid="query-menu-copy-sq-1"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledWith(savedQueryFixture.sql_text)

    // Add to basket from popup menu
    await wrapper.find('[data-testid="query-menu-btn-sq-1"]').trigger('click')
    await wrapper.find('[data-testid="query-add-basket-btn-sq-1"]').trigger('click')
    expect(basket.savedQueryIds).toEqual(['sq-1'])

    // Duplicate opens QueryFormModal with "(copia)"
    await wrapper.find('[data-testid="query-menu-btn-sq-1"]').trigger('click')
    await wrapper.find('[data-testid="query-menu-dup-sq-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-form-modal"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="query-title-input"]').element as HTMLInputElement).value).toContain('(copia)')
    await wrapper.find('[data-testid="query-form-modal"] button[type="button"]').trigger('click')
    await flushPromises()

    // Delete requires confirmation modal
    await wrapper.find('[data-testid="query-menu-btn-sq-1"]').trigger('click')
    await wrapper.find('[data-testid="query-delete-btn-sq-1"]').trigger('click')
    expect(wrapper.find('[data-testid="query-delete-modal"]').exists()).toBe(true)
    expect(deleteSavedQuery).not.toHaveBeenCalled()
    await wrapper.find('[data-testid="query-delete-confirm-btn"]').trigger('click')
    await flushPromises()
    expect(deleteSavedQuery).toHaveBeenCalledWith('sq-1')

    // Import JSON modal requires explicit server selection before applying and refreshes list
    await wrapper.find('[data-testid="query-import-lib-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="query-import-modal"]').exists()).toBe(true)
    await wrapper.find('[data-testid="query-import-textarea"]').setValue('[{"title":"Consulta Importada","sql_text":"SELECT 1"}]')
    expect((wrapper.find('[data-testid="query-import-apply-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    await wrapper.find('#import-target-srv').setValue('srv-sql')
    expect((wrapper.find('[data-testid="query-import-apply-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    await wrapper.find('[data-testid="query-import-apply-btn"]').trigger('click')
    await flushPromises()
    expect(importSavedQueriesJSON).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="saved-query-item-sq-imp"]').text()).toContain('Consulta Importada')
  })

  it('opens QueryFormModal prefilled when pendingQueryDraft arrives from Explorer', async () => {
    setApiOverride(makeMockApi())
    const appStore = useAppStore()
    appStore.openNewQueryDraft({
      serverId: 'srv-sql',
      databaseId: 'db-park',
      databaseName: 'GSYS_Estacionamientos',
      title: 'Consulta dbo.sp_Cierre',
      relatedRoutineId: 'rt-cierre',
      recommendedAccount: 'app_parking_ro',
      sqlText: 'SELECT TOP 20 * FROM dbo.Cierre',
    })

    const wrapper = mount(QueriesView)
    await flushPromises()

    expect(wrapper.find('[data-testid="query-form-modal"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="query-title-input"]').element as HTMLInputElement).value).toBe('Consulta dbo.sp_Cierre')
    expect((wrapper.find('[data-testid="query-account-input"]').element as HTMLInputElement).value).toBe('app_parking_ro')
  })

  it('paginates >50 result rows and >12 columns in QueryResultsPanel while keeping full export data', async () => {
    const manyCols = Array.from({ length: 14 }, (_, i) => `col_${i + 1}`)
    const manyRows = Array.from({ length: 55 }, (_, r) => manyCols.map((c) => `${c}_r${r + 1}`))
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(globalThis.navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    setApiOverride(
      makeMockApi({
        executeReadOnlyQuery: vi.fn().mockResolvedValue({
          columns: manyCols,
          rows: manyRows,
          row_count: 55,
          truncated: false,
          max_rows: 500,
          duration_ms: 8,
          database: 'GSYS_Estacionamientos',
        }),
      })
    )

    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="results-row-pagination"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="results-col-pagination"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="query-results-panel"] table').text()).toContain('col_1_r1')
    expect(wrapper.find('[data-testid="query-results-panel"] table').text()).not.toContain('col_14')

    await wrapper.find('[data-testid="results-rows-next"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-results-panel"] table').text()).toContain('col_1_r51')

    await wrapper.find('[data-testid="results-cols-next"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-results-panel"] table').text()).toContain('col_14_r51')

    // Full JSON copy still serializes all 55 rows and 14 columns.
    await wrapper.find('[data-testid="results-copy-json"]').trigger('click')
    await flushPromises()
    const copied = JSON.parse(String(writeText.mock.calls[0]?.[0] ?? '[]'))
    expect(copied).toHaveLength(55)
    expect(Object.keys(copied[0])).toHaveLength(14)

    // B4: paginator buttons carry accessible aria-labels
    expect(wrapper.find('[data-testid="results-rows-prev"]').attributes('aria-label')).toBeTruthy()
    expect(wrapper.find('[data-testid="results-rows-next"]').attributes('aria-label')).toBeTruthy()
    expect(wrapper.find('[data-testid="results-cols-prev"]').attributes('aria-label')).toBeTruthy()
    expect(wrapper.find('[data-testid="results-cols-next"]').attributes('aria-label')).toBeTruthy()
  })

  it('B3/B6: unlocks executing when runner resets mid-flight and exports executedSql', async () => {
    const { default: QueryRunnerModal } = await import('../components/QueryRunnerModal.vue')
    let resolveExec!: (res: ReadOnlyQueryResult) => void
    const executeReadOnlyQuery = vi
      .fn()
      .mockResolvedValueOnce(execResultFixture)
      .mockImplementationOnce(
        () => new Promise<ReadOnlyQueryResult>((r) => {
          resolveExec = r
        })
      )
    const exportReadOnlyQueryToFile = vi.fn().mockResolvedValue({
      export_id: 'exp-1',
      file_path: 'C:/tmp/out.csv',
      format: 'csv',
      row_count: 2,
      truncated: false,
      duration_ms: 5,
      database: 'GSYS_Estacionamientos',
      cancelled: false,
    })

    setApiOverride(makeMockApi({ executeReadOnlyQuery, exportReadOnlyQueryToFile }))
    const runnerWrapper = mount(QueryRunnerModal, {
      props: { open: true, query: savedQueryFixture, server: serverFixture, autoRun: false },
    })
    await flushPromises()

    await runnerWrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()
    await runnerWrapper.find('[data-testid="results-save-csv"]').trigger('click')
    await flushPromises()
    expect(exportReadOnlyQueryToFile).toHaveBeenCalledWith(
      expect.objectContaining({ sql_text: savedQueryFixture.sql_text })
    )

    // Trigger pending second run, then close modal prop to run clearSensitiveRunnerState mid-flight
    await runnerWrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    expect((runnerWrapper.find('[data-testid="query-execute-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    await runnerWrapper.setProps({ open: false })
    await flushPromises()
    await runnerWrapper.setProps({ open: true })
    await flushPromises()
    expect((runnerWrapper.find('[data-testid="query-execute-btn"]').element as HTMLButtonElement).disabled).toBe(false)
    resolveExec(execResultFixture)
    await flushPromises()
  })

  it('B4: prunes selectedServerFilter and importTargetServerId on catalogVersion reload when server is deleted', async () => {
    const { useServersStore } = await import('../stores/servers')
    const listServers = vi
      .fn()
      .mockResolvedValueOnce([serverFixture])
      .mockResolvedValueOnce([])
    setApiOverride(makeMockApi({ listServers }))

    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-server-filter"]').setValue('srv-sql')
    await wrapper.find('[data-testid="query-import-lib-btn"]').trigger('click')
    await flushPromises()
    await wrapper.find('#import-target-srv').setValue('srv-sql')
    await flushPromises()

    const serversStore = useServersStore()
    serversStore.bumpCatalogVersion()
    await flushPromises()

    expect((wrapper.find('[data-testid="query-server-filter"]').element as HTMLSelectElement).value).toBe('')
    expect((wrapper.find('#import-target-srv').element as HTMLSelectElement).value).toBe('')
  })

  it('supports DBeaver-style column sorting, cell/row JSON inspector, and TSV copy + streaming export', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(globalThis.navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })
    const exportReadOnlyQueryToFile = vi.fn().mockResolvedValue({
      export_id: 'exp-tsv',
      file_path: 'C:/exports/tickets.tsv',
      format: 'tsv',
      row_count: 3,
      truncated: false,
      duration_ms: 9,
      database: 'GSYS_Estacionamientos',
      cancelled: false,
    })
    setApiOverride(
      makeMockApi({
        exportReadOnlyQueryToFile,
        executeReadOnlyQuery: vi.fn().mockResolvedValue({
          columns: ['ticket_id', 'monto', 'payload'],
          rows: [
            [1, 100, '{"ok":true}'],
            [2, 20, null],
            [3, 5, 'nota'],
          ],
          row_count: 3,
          truncated: false,
          max_rows: 500,
          duration_ms: 6,
          database: 'GSYS_Estacionamientos',
        }),
      })
    )

    const wrapper = mount(QueriesView)
    await flushPromises()
    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()

    // Numeric sort ascending puts monto=5 in first row
    await wrapper.find('[data-testid="results-sort-monto"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="result-cell-0-monto"]').text()).toBe('5')

    // Second click sorts descending (monto=100 first)
    await wrapper.find('[data-testid="results-sort-monto"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="result-cell-0-monto"]').text()).toBe('100')

    // Click JSON payload cell -> opens Value Inspector pretty-printed and allows copy
    await wrapper.find('[data-testid="result-cell-0-payload"]').trigger('click')
    await flushPromises()
    const inspector = wrapper.find('[data-testid="results-cell-inspector"]')
    expect(inspector.exists()).toBe(true)
    expect(inspector.text()).toContain('"ok": true')
    await wrapper.find('[data-testid="results-inspector-copy-cell"]').trigger('click')
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining('"ok": true'))

    // TSV clipboard copy and TSV streaming export
    await wrapper.find('[data-testid="results-copy-tsv"]').trigger('click')
    expect(writeText).toHaveBeenLastCalledWith(expect.stringContaining('ticket_id\tmonto\tpayload'))

    await wrapper.find('[data-testid="results-save-tsv"]').trigger('click')
    await flushPromises()
    expect(exportReadOnlyQueryToFile).toHaveBeenCalledWith(
      expect.objectContaining({ format: 'tsv' })
    )
  })

  it('displays SQL column types in result headers, column selector, and cell inspector', async () => {
    setApiOverride(
      makeMockApi({
        executeReadOnlyQuery: vi.fn().mockResolvedValue({
          ...execResultFixture,
          column_types: ['int', 'varchar(20)', 'decimal(18,2)'],
        }),
      })
    )

    const wrapper = mount(QueriesView)
    await flushPromises()
    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="results-col-type-ticket_id"]').text()).toBe('int')
    expect(wrapper.get('[data-testid="results-col-type-patente"]').text()).toBe('varchar(20)')
    expect(wrapper.get('[data-testid="results-col-type-monto"]').text()).toBe('decimal(18,2)')

    const montoCheckboxLabel = wrapper.get('[data-testid="result-col-checkbox-monto"]').element.parentElement
    expect(montoCheckboxLabel?.textContent).toContain('(decimal(18,2))')

    await wrapper.find('[data-testid="result-cell-0-monto"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[data-testid="results-inspector-col-type"]').text()).toBe('decimal(18,2)')
  })

  it('enforces enterprise_policy disable_adhoc_queries in QueriesView and QueryRunnerModal while keeping saved queries readable', async () => {
    const executeReadOnlyQuery = vi.fn().mockResolvedValue(execResultFixture)
    const exportReadOnlyQueryToFile = vi.fn()
    setApiOverride(makeMockApi({ executeReadOnlyQuery, exportReadOnlyQueryToFile }))

    const appStore = useAppStore()
    appStore.status = {
      ...appStore.status,
      enterprise_policy: {
        active: true,
        source: 'file',
        organization_name: 'Acme Corp',
        block_amber_override: false,
        disable_adhoc_queries: true,
        require_ticket_for_amber: false,
        require_tls_strict: false,
        disable_remote_ai: false,
        enforce_host_redaction: false,
      },
    }

    const wrapper = mount(QueriesView)
    await flushPromises()

    // Saved queries remain readable, IT banner is shown, Run button is disabled
    expect(wrapper.find('[data-testid="queries-policy-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="saved-query-item-sq-1"]').text()).toContain('Tickets vigentes')
    expect((wrapper.find('[data-testid="query-run-btn-sq-1"]').element as HTMLButtonElement).disabled).toBe(true)

    // Save & Run button in QueryFormModal is disabled
    await wrapper.find('[data-testid="query-new-btn"]').trigger('click')
    await flushPromises()
    expect((wrapper.find('[data-testid="query-save-run-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    await wrapper.find('[data-testid="query-form-modal"] button').trigger('click')
    await flushPromises()

    // Inspecting query opens QueryRunnerModal in read-only mode with IT banner & disabled Execute
    await wrapper.find('[data-testid="query-menu-btn-sq-1"]').trigger('click')
    await wrapper.find('[data-testid="query-menu-view-sq-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-runner-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="runner-policy-block-banner"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="query-execute-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()
    expect(executeReadOnlyQuery).not.toHaveBeenCalled()

    // Direct QueryRunnerModal mount with autoRun=true must also block auto-execution & disable export buttons
    const { default: QueryRunnerModal } = await import('../components/QueryRunnerModal.vue')
    const { default: QueryResultsPanel } = await import('../components/QueryResultsPanel.vue')
    const runnerWrapper = mount(QueryRunnerModal, {
      props: { open: true, query: savedQueryFixture, server: serverFixture, autoRun: true },
    })
    await flushPromises()
    expect(executeReadOnlyQuery).not.toHaveBeenCalled()
    expect(runnerWrapper.find('[data-testid="runner-policy-block-banner"]').exists()).toBe(true)
    expect((runnerWrapper.find('[data-testid="query-execute-btn"]').element as HTMLButtonElement).disabled).toBe(true)

    const resultsWrapper = mount(QueryResultsPanel, {
      props: {
        result: execResultFixture,
        title: savedQueryFixture.title,
        exportContext: {
          serverId: 'srv-sql',
          databaseName: 'GSYS_Estacionamientos',
          sqlText: savedQueryFixture.sql_text,
          ephemeralPassword: '',
        },
      },
    })
    await flushPromises()
    for (const fmt of ['csv', 'tsv', 'json', 'md']) {
      const btn = resultsWrapper.find(`[data-testid="results-save-${fmt}"]`)
      expect((btn.element as HTMLButtonElement).disabled).toBe(true)
      await btn.trigger('click')
    }
    await flushPromises()
    expect(exportReadOnlyQueryToFile).not.toHaveBeenCalled()
  })

  it('opens existing saved query in read-only QueryRunnerModal when pendingSavedQueryId deep-link triggers under disable_adhoc_queries', async () => {
    const executeReadOnlyQuery = vi.fn().mockResolvedValue(execResultFixture)
    const saveSavedQuery = vi.fn()
    setApiOverride(makeMockApi({ executeReadOnlyQuery, saveSavedQuery }))

    const appStore = useAppStore()
    appStore.status = {
      ...appStore.status,
      enterprise_policy: {
        active: true,
        source: 'file',
        organization_name: 'Acme Corp',
        block_amber_override: false,
        disable_adhoc_queries: true,
        require_ticket_for_amber: false,
        require_tls_strict: false,
        disable_remote_ai: false,
        enforce_host_redaction: false,
      },
    }

    appStore.openSavedQueryById('sq-1')
    expect(appStore.activeTab).toBe('queries')

    const wrapper = mount(QueriesView)
    await flushPromises()

    expect(appStore.pendingSavedQueryId).toBeNull()
    expect(wrapper.find('[data-testid="query-form-modal"]').exists()).toBe(false)
    const runner = wrapper.find('[data-testid="query-runner-modal"]')
    expect(runner.exists()).toBe(true)
    expect(runner.text()).toContain(savedQueryFixture.title)
    expect(wrapper.find('[data-testid="runner-policy-block-banner"]').exists()).toBe(true)
    expect((wrapper.find('[data-testid="runner-sql-textarea"]').element as HTMLTextAreaElement).readOnly).toBe(true)
    expect((wrapper.find('[data-testid="query-execute-btn"]').element as HTMLButtonElement).disabled).toBe(true)
    expect(executeReadOnlyQuery).not.toHaveBeenCalled()
    expect(saveSavedQuery).not.toHaveBeenCalled()

    // Closing and triggering openSavedQueryById again on a mounted view also opens read-only runner without duplicating
    await wrapper.find('[data-testid="query-runner-modal"] button[aria-label="Cerrar"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-runner-modal"]').exists()).toBe(false)

    appStore.openSavedQueryById('sq-1')
    await flushPromises()
    expect(appStore.pendingSavedQueryId).toBeNull()
    expect(wrapper.find('[data-testid="query-runner-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="query-form-modal"]').exists()).toBe(false)
    expect(executeReadOnlyQuery).not.toHaveBeenCalled()
    expect(saveSavedQuery).not.toHaveBeenCalled()
  })

  it('preserves pendingSavedQueryId triggered while initial QueriesView fetch is still in flight', async () => {
    let resolveQueries!: (val: SavedQueryRecord[]) => void
    const listSavedQueries = vi.fn().mockImplementation(
      () =>
        new Promise<SavedQueryRecord[]>((resolve) => {
          resolveQueries = resolve
        })
    )
    const executeReadOnlyQuery = vi.fn()
    setApiOverride(makeMockApi({ listSavedQueries, executeReadOnlyQuery }))

    const appStore = useAppStore()
    appStore.status = {
      ...appStore.status,
      enterprise_policy: {
        active: true,
        source: 'file',
        organization_name: 'Acme Corp',
        block_amber_override: false,
        disable_adhoc_queries: true,
        require_ticket_for_amber: false,
        require_tls_strict: false,
        disable_remote_ai: false,
        enforce_host_redaction: false,
      },
    }

    const wrapper = mount(QueriesView)
    // Trigger deep-link before listSavedQueries resolves
    appStore.openSavedQueryById('sq-1')
    await flushPromises()
    expect(appStore.pendingSavedQueryId).toBe('sq-1')

    resolveQueries([savedQueryFixture])
    await flushPromises()

    expect(appStore.pendingSavedQueryId).toBeNull()
    expect(wrapper.find('[data-testid="query-runner-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="query-runner-modal"]').text()).toContain(savedQueryFixture.title)
    expect(wrapper.find('[data-testid="query-form-modal"]').exists()).toBe(false)
    expect(executeReadOnlyQuery).not.toHaveBeenCalled()
  })
})
