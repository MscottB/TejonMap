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

  it('opens QueryRunnerModal on Run, auto-executes RO query, streams full file export, and allows cancelling export', async () => {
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
    const executeReadOnlyQuery = vi.fn().mockResolvedValue(execResultFixture)
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    setApiOverride(makeMockApi({ exportReadOnlyQueryToFile, cancelQueryExport, executeReadOnlyQuery }))
    const basket = useContextBasketStore()
    const wrapper = mount(QueriesView)
    await flushPromises()

    // Clicking Run opens runner modal and auto-executes
    await wrapper.find('[data-testid="query-run-btn-sq-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="query-runner-modal"]').exists()).toBe(true)
    expect(executeReadOnlyQuery).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="query-results-panel"]').text()).toContain('ABCD12')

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
    expect(JSON.parse(writeText.mock.calls[0][0])).toEqual([
      { ticket_id: 101, monto: 2500 },
      { ticket_id: 102, monto: 5000 },
    ])

    await wrapper.find('[data-testid="runner-add-basket-btn"]').trigger('click')
    expect(basket.savedQueryIds).toEqual(['sq-1'])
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

    // Import JSON modal refreshes list
    await wrapper.find('[data-testid="query-import-lib-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="query-import-modal"]').exists()).toBe(true)
    await wrapper.find('[data-testid="query-import-textarea"]').setValue('[{"title":"Consulta Importada","sql_text":"SELECT 1"}]')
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
})
