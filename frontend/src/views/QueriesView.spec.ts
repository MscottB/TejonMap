import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import QueriesView from './QueriesView.vue'
import { resetModalStackForTests } from '../composables/useModalA11y'
import { useAppStore } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'
import {
  resetApiOverride,
  setApiOverride,
  type CatalogBookmarkRecord,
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
    // Earlier tests leave their modals open and mounted; their Escape/focus handling must not leak into the next one.
    resetModalStackForTests()
  })

  afterEach(() => {
    resetApiOverride()
    vi.restoreAllMocks()
    window.localStorage.removeItem('tejonmap.queries.maxRows')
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

    // Folders stay contiguous across pages: 23 "Auditoría" + the first 2 of 5 "Cobros" fill page 1
    expect(wrapper.find('[data-testid="saved-query-item-sq-28"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="saved-query-item-sq-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="saved-query-item-sq-5"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="query-group-header-Cobros"]').text()).toContain('2 / 5')

    // Page 2 reveals the rest of "Cobros"
    await wrapper.find('[data-testid="queries-next-page"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="saved-query-item-sq-5"]').exists()).toBe(true)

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

    // Search also matches the server name; flat title sort puts #28 before #7 on page 1
    await wrapper.find('[data-testid="query-search-input"]').setValue('parkingsql')
    expect(wrapper.text()).toContain('Mostrando 28 de 28')
    await wrapper.find('[data-testid="query-groupby-toggle"]').trigger('click')
    await wrapper.find('[data-testid="query-sort-select"]').setValue('title')
    expect(wrapper.find('[data-testid="saved-query-item-sq-28"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="saved-query-item-sq-7"]').exists()).toBe(false)
  })

  it('filters the library by engine and database and caps the group pills', async () => {
    const pgSrv: ServerView = { ...serverFixture, id: 'srv-pg', name: 'BillingPG', engine: 'postgres' }
    const list: SavedQueryRecord[] = [
      savedQueryFixture,
      { ...savedQueryFixture, id: 'sq-pg', server_id: 'srv-pg', database_name: 'billing', group_name: 'G00' },
      ...Array.from({ length: 13 }, (_, i) => ({
        ...savedQueryFixture,
        id: `sq-g${i + 1}`,
        group_name: `G${String(i + 1).padStart(2, '0')}`,
      })),
    ]
    setApiOverride(
      makeMockApi({
        listServers: vi.fn().mockResolvedValue([serverFixture, pgSrv]),
        listSavedQueries: vi.fn().mockResolvedValue(list),
      })
    )
    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-engine-filter"]').setValue('postgres')
    expect(wrapper.find('[data-testid="saved-query-item-sq-pg"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="saved-query-item-sq-1"]').exists()).toBe(false)
    await wrapper.find('[data-testid="queries-clear-filters"]').trigger('click')

    await wrapper.find('[data-testid="query-database-filter"]').setValue('billing')
    expect(wrapper.text()).toContain('Mostrando 1 de 15')
    // Narrowing to a server without that database drops the database filter instead of hiding everything
    await wrapper.find('[data-testid="query-server-filter"]').setValue('srv-sql')
    expect(wrapper.text()).toContain('Mostrando 14 de 15')

    // 15 folders (Cobros, G00..G13): only the first 12 pills render until expanded
    expect(wrapper.find('[data-testid="query-pill-G13"]').exists()).toBe(false)
    await wrapper.find('[data-testid="query-pills-toggle"]').trigger('click')
    expect(wrapper.find('[data-testid="query-pill-G13"]').exists()).toBe(true)
  })

  it('shows backend rejections in full where the user is looking (runner via Ctrl+Enter, form, import modal)', async () => {
    // Wails rejects with the Go error as a plain string, not an Error
    const guardMsg =
      'Consulta bloqueada por el firewall de solo lectura (read-only firewall blocked non-read query: system function pg_sleep is not on the read-only allow list)'
    const executeReadOnlyQuery = vi.fn().mockRejectedValue(guardMsg)
    setApiOverride(
      makeMockApi({
        executeReadOnlyQuery,
        saveSavedQuery: vi.fn().mockRejectedValue(guardMsg),
        importSavedQueriesJSON: vi.fn().mockRejectedValue(guardMsg),
      })
    )
    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="runner-sql-textarea"]').trigger('keydown', { key: 'Enter', ctrlKey: true })
    await flushPromises()
    expect(executeReadOnlyQuery).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="runner-error"]').text()).toBe(guardMsg)
    await wrapper.find('[data-testid="query-runner-modal"] button[aria-label="Cerrar"]').trigger('click')

    await wrapper.find('[data-testid="query-edit-btn-sq-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="query-form-modal"] form').trigger('submit')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-form-error"]').text()).toBe(guardMsg)
    await wrapper.find('[data-testid="query-form-modal"] button[type="button"]').trigger('click')

    await wrapper.find('[data-testid="query-import-lib-btn"]').trigger('click')
    await wrapper.find('[data-testid="query-import-textarea"]').setValue('[{"title":"x","sql_text":"SELECT pg_sleep(1)"}]')
    await wrapper.find('#import-target-srv').setValue('srv-sql')
    await wrapper.find('[data-testid="query-import-apply-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-import-modal"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="query-import-error"]').text()).toBe(guardMsg)
  })

  it('drops the previous server database when the server changes in QueryFormModal', async () => {
    const pgSrv: ServerView = { ...serverFixture, id: 'srv-pg', name: 'BillingPG', engine: 'postgres' }
    const saveSavedQuery = vi.fn().mockImplementation(async (rec: SavedQueryRecord) => rec)
    setApiOverride(
      makeMockApi({
        listServers: vi.fn().mockResolvedValue([serverFixture, pgSrv]),
        listServerDatabases: vi.fn().mockImplementation(async (id: string) => (id === 'srv-sql' ? [dbFixture] : [])),
        saveSavedQuery,
      })
    )
    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-edit-btn-sq-1"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="query-server-select"]').setValue('srv-pg')
    await flushPromises()
    await wrapper.find('[data-testid="query-form-modal"] form').trigger('submit')
    await flushPromises()
    expect(saveSavedQuery).toHaveBeenCalledWith(
      expect.objectContaining({ server_id: 'srv-pg', database_id: '', database_name: '' })
    )
  })

  it('renders duplicate column names side by side and explains an on-screen filter without matches', async () => {
    const { default: QueryResultsPanel } = await import('../components/QueryResultsPanel.vue')
    setApiOverride(makeMockApi())
    const panel = mount(QueryResultsPanel, {
      props: {
        result: { ...execResultFixture, columns: ['id', 'id'], rows: [[7, 8]], row_count: 1 },
        title: 'dup',
      },
    })
    await flushPromises()
    expect(panel.findAll('tbody td').map((td) => td.text())).toEqual(['1', '7', '8'])
    expect(panel.find('[data-testid="results-row-range"]').text()).toBe('Filas 1–1 de 1')

    await panel.find('[data-testid="results-row-filter"]').setValue('zzz')
    expect(panel.find('[data-testid="results-empty"]').text()).toBe('Ninguna fila coincide con el filtro en pantalla.')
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

  it('shows catalog marks (app label, favorite, marker, status) in every database picker, marked ones first', async () => {
    const bookmark = (targetId: string, tags: string[], isFavorite = false): CatalogBookmarkRecord => ({
      id: `bm-${targetId}`,
      target_kind: 'database',
      target_id: targetId,
      server_id: 'srv-sql',
      database_id: targetId,
      label: '',
      group_name: '',
      tags,
      is_favorite: isFavorite,
      recommended_account: '',
      notes: '',
      created_at: '',
      updated_at: '',
    })
    const listCatalogBookmarks = vi.fn().mockResolvedValue([
      bookmark('db-park', ['marker:important', 'app:Parking']),
      bookmark('db-arch', ['db_status:backup'], true),
      // A label alone is shown but does not count as a mark
      bookmark('db-erp', ['app:Facturación']),
    ])
    setApiOverride(
      makeMockApi({
        listCatalogBookmarks,
        // Catalog order is alphabetical: the two marked ones must jump ahead of CoreERP
        listServerDatabases: vi.fn().mockResolvedValue([
          { ...dbFixture, id: 'db-arch', name: 'Archivo' },
          { ...dbFixture, id: 'db-erp', name: 'CoreERP' },
          dbFixture,
        ]),
        listSavedQueries: vi.fn().mockResolvedValue([
          savedQueryFixture,
          { ...savedQueryFixture, id: 'sq-erp', database_id: 'db-erp', database_name: 'CoreERP' },
        ]),
      })
    )
    const wrapper = mount(QueriesView)
    await flushPromises()

    // Library filter (lists database names used by the saved queries)
    const filter = wrapper.find('[data-testid="query-database-filter"]')
    expect(filter.findAll('optgroup').map((g) => g.attributes('label'))).toEqual(['Marcadas en el catálogo', 'Otras bases'])
    expect(filter.findAll('option').map((o) => o.text())).toEqual([
      'Todas las bases',
      'GSYS_Estacionamientos (Parking) — Importante',
      'CoreERP (Facturación)',
    ])
    await filter.setValue('CoreERP')
    expect(wrapper.text()).toContain('Mostrando 1 de 2')
    await wrapper.find('[data-testid="queries-clear-filters"]').trigger('click')

    // New/edit form: marked first, the saved database stays selected
    await wrapper.find('[data-testid="query-edit-btn-sq-1"]').trigger('click')
    await flushPromises()
    const dbSelect = wrapper.find('[data-testid="query-db-select"]')
    expect(dbSelect.findAll('option').map((o) => o.text())).toEqual([
      'Por defecto del servidor',
      '★ Archivo — Respaldo / Backup',
      'GSYS_Estacionamientos (Parking) — Importante',
      'CoreERP (Facturación)',
    ])
    expect((dbSelect.element as HTMLSelectElement).value).toBe('db-park')
    await wrapper.find('[data-testid="query-form-modal"] button[type="button"]').trigger('click')

    // Runner header names the target database the same way
    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="runner-database"]').text()).toContain('GSYS_Estacionamientos (Parking) — Importante')

    // Loaded once for the whole view, not per picker or per render
    expect(listCatalogBookmarks).toHaveBeenCalledTimes(1)
    expect(listCatalogBookmarks).toHaveBeenCalledWith('database', '', '', false, '')
  })

  it('keeps the plain database list when nothing is marked or the bookmarks cannot be loaded', async () => {
    setApiOverride(makeMockApi({ listCatalogBookmarks: vi.fn().mockRejectedValue('boom') }))
    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-edit-btn-sq-1"]').trigger('click')
    await flushPromises()
    const dbSelect = wrapper.find('[data-testid="query-db-select"]')
    expect(dbSelect.findAll('optgroup')).toHaveLength(0)
    expect(dbSelect.findAll('option').map((o) => o.text())).toEqual(['Por defecto del servidor', 'GSYS_Estacionamientos'])
  })

  it('offers row limits up to 10000, sends the choice as max_rows, remembers it and says how to get past a cut result', async () => {
    const executeReadOnlyQuery = vi.fn().mockResolvedValue({ ...execResultFixture, truncated: true, max_rows: 5000 })
    setApiOverride(makeMockApi({ executeReadOnlyQuery }))
    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    const limit = wrapper.find('[data-testid="runner-max-rows"]')
    expect(limit.findAll('option').map((o) => o.text())).toEqual(['100', '500', '1000', '5000', '10000'])
    expect((limit.element as HTMLSelectElement).value).toBe('500')

    await limit.setValue('5000')
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()
    expect(executeReadOnlyQuery).toHaveBeenCalledWith(expect.objectContaining({ max_rows: 5000 }))

    const banner = wrapper.find('[data-testid="query-results-truncated"]').text()
    expect(banner).toContain('5000')
    expect(banner).toContain('Máx. filas')
    expect(banner).toContain('exportar todas las filas')
    expect(wrapper.find('[data-testid="results-page-size-select"]').findAll('option').map((o) => o.text())).toContain('500')

    // A fresh runner (new session of the view) starts from the last choice
    wrapper.unmount()
    const again = mount(QueriesView)
    await flushPromises()
    await again.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    expect((again.find('[data-testid="runner-max-rows"]').element as HTMLSelectElement).value).toBe('5000')
  })

  it('operates the row action menu from the keyboard and closes it on Escape, outside click and scroll', async () => {
    setApiOverride(makeMockApi())
    const wrapper = mount(QueriesView, { attachTo: document.body })
    await flushPromises()
    const focusedId = () => (document.activeElement as HTMLElement | null)?.dataset.testid
    const trigger = wrapper.find('[data-testid="query-menu-btn-sq-1"]')
    const popup = () => wrapper.find('[data-testid="query-menu-popup-sq-1"]')

    // ArrowDown on the trigger opens the menu and lands on its first item
    ;(trigger.element as HTMLElement).focus()
    await trigger.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    expect(popup().exists()).toBe(true)
    expect(trigger.attributes('aria-expanded')).toBe('true')
    // position:fixed is what keeps the table's scroll box from clipping it on the last rows
    expect(popup().classes()).toContain('fixed')
    expect(focusedId()).toBe('query-menu-view-sq-1')

    await popup().trigger('keydown', { key: 'ArrowDown' })
    expect(focusedId()).toBe('query-menu-copy-sq-1')
    await popup().trigger('keydown', { key: 'End' })
    expect(focusedId()).toBe('query-delete-btn-sq-1')
    await popup().trigger('keydown', { key: 'ArrowDown' })
    expect(focusedId()).toBe('query-menu-view-sq-1')
    await popup().trigger('keydown', { key: 'ArrowUp' })
    expect(focusedId()).toBe('query-delete-btn-sq-1')

    // Escape closes and hands focus back to the trigger
    await popup().trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(popup().exists()).toBe(false)
    expect(focusedId()).toBe('query-menu-btn-sq-1')

    await trigger.trigger('click')
    expect(popup().exists()).toBe(true)
    document.body.click()
    await flushPromises()
    expect(popup().exists()).toBe(false)

    await trigger.trigger('click')
    window.dispatchEvent(new Event('scroll'))
    await flushPromises()
    expect(popup().exists()).toBe(false)

    // Choosing an action that opens a modal: focus comes back to the trigger when the modal closes
    await trigger.trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="query-delete-btn-sq-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-delete-modal"]').exists()).toBe(true)
    await wrapper.find('[data-testid="query-delete-modal"] button').trigger('click')
    await flushPromises()
    expect(focusedId()).toBe('query-menu-btn-sq-1')

    wrapper.unmount()
  })

  it('lays the runner out with fixed header and footer and the results grid as the scrolling region', async () => {
    setApiOverride(makeMockApi())
    const wrapper = mount(QueriesView)
    await flushPromises()
    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()

    // Fixed-height frame that never scrolls as a whole
    const frame = wrapper.find('[data-testid="runner-modal-frame"]')
    expect(frame.classes()).toEqual(expect.arrayContaining(['flex', 'flex-col', 'h-[92vh]', 'overflow-hidden']))
    expect(frame.find('header [data-testid="query-execute-btn"]').exists()).toBe(true)
    expect(frame.find('header [data-testid="runner-max-rows"]').exists()).toBe(true)
    expect(frame.find('footer [data-testid="runner-live-data-warning"]').exists()).toBe(true)
    // Before the first run the editor uses the free height
    expect(wrapper.find('[data-testid="runner-sql-section"]').classes()).toContain('flex-1')

    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()

    // After a run the editor is bounded and folded, and the grid takes the remaining height and scrolls
    expect(wrapper.find('[data-testid="runner-sql-section"]').classes()).toContain('shrink-0')
    expect(wrapper.find('[data-testid="runner-sql-textarea"]').exists()).toBe(false)
    await wrapper.find('[data-testid="runner-toggle-sql"]').trigger('click')
    expect(wrapper.find('[data-testid="runner-sql-textarea"]').classes()).toContain('max-h-[30vh]')

    const grid = wrapper.find('[data-testid="results-grid-scroll"]')
    expect(grid.classes()).toEqual(expect.arrayContaining(['flex-1', 'overflow-auto']))
    expect(grid.find('thead').classes()).toContain('sticky')
    expect(frame.find('[data-testid="query-results-panel"]').classes()).toEqual(expect.arrayContaining(['flex-1', 'min-h-0']))

    // The column picker is folded by default and still drives the grid
    const colsToggle = wrapper.find('[data-testid="results-cols-toggle"]')
    expect(colsToggle.attributes('aria-expanded')).toBe('false')
    await colsToggle.trigger('click')
    expect(colsToggle.attributes('aria-expanded')).toBe('true')
    expect(colsToggle.text()).toContain('(3/3)')
  })
})
