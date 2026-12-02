import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import QueriesView from './QueriesView.vue'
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

describe('QueriesView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  afterEach(() => {
    resetApiOverride()
    vi.restoreAllMocks()
  })

  it('lists saved queries, executes RO SQL, filters columns on screen & export, and adds to AI basket', async () => {
    const saveTextExportFile = vi.fn().mockResolvedValue('C:/exports/tickets.csv')
    const executeReadOnlyQuery = vi.fn().mockResolvedValue(execResultFixture)
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    setApiOverride(makeMockApi({ saveTextExportFile, executeReadOnlyQuery }))
    const basket = useContextBasketStore()
    const wrapper = mount(QueriesView)
    await flushPromises()

    // Select query from sidebar
    await wrapper.find('[data-testid="saved-query-item-sq-1"] button').trigger('click')
    await flushPromises()
    expect((wrapper.find('[data-testid="query-title-input"]').element as HTMLInputElement).value).toBe('Tickets vigentes')

    // Execute RO query
    await wrapper.find('[data-testid="query-execute-btn"]').trigger('click')
    await flushPromises()
    expect(executeReadOnlyQuery).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="query-results-panel"]').text()).toContain('ABCD12')

    // Uncheck column 'patente' -> hidden from table & excluded from exported CSV
    await wrapper.find('[data-testid="result-col-checkbox-patente"]').setValue(false)
    await flushPromises()
    const panelText = wrapper.find('[data-testid="query-results-panel"]').text()
    expect(panelText).not.toContain('ABCD12')
    expect(panelText).toContain('2500')

    await wrapper.find('[data-testid="results-save-csv"]').trigger('click')
    await flushPromises()
    expect(saveTextExportFile).toHaveBeenCalledTimes(1)
    const csvPayload = saveTextExportFile.mock.calls[0][3] as string
    expect(csvPayload).toContain('ticket_id,monto')
    expect(csvPayload).not.toContain('patente')
    expect(csvPayload).not.toContain('ABCD12')

    // Copy JSON to clipboard respecting selected columns
    await wrapper.find('[data-testid="results-copy-json"]').trigger('click')
    await flushPromises()
    expect(writeText).toHaveBeenCalledTimes(1)
    expect(JSON.parse(writeText.mock.calls[0][0])).toEqual([
      { ticket_id: 101, monto: 2500 },
      { ticket_id: 102, monto: 5000 },
    ])

    // Add query to AI Context Builder basket
    await wrapper.find('[data-testid="query-add-basket-btn"]').trigger('click')
    expect(basket.savedQueryIds).toEqual(['sq-1'])
  })

  it('saves a new RO query and imports queries from JSON', async () => {
    const importedRec = { ...savedQueryFixture, id: 'sq-imp', title: 'Consulta Importada' }
    const listSavedQueries = vi
      .fn()
      .mockResolvedValueOnce([savedQueryFixture])
      .mockResolvedValue([savedQueryFixture, importedRec])
    const saveSavedQuery = vi.fn().mockImplementation(async (rec: SavedQueryRecord) => ({
      ...rec,
      id: 'sq-created',
    }))
    const importSavedQueriesJSON = vi.fn().mockResolvedValue([importedRec])
    setApiOverride(makeMockApi({ listSavedQueries, saveSavedQuery, importSavedQueriesJSON }))
    const wrapper = mount(QueriesView)
    await flushPromises()

    await wrapper.find('[data-testid="query-new-btn"]').trigger('click')
    await wrapper.find('[data-testid="query-title-input"]').setValue('Saldos diarios')
    await wrapper.find('[data-testid="query-group-input"]').setValue('Auditoría')
    await wrapper.find('[data-testid="query-tags-input"]').setValue('ejemplo, diario')
    await wrapper.find('[data-testid="query-sql-input"]').setValue('SELECT COUNT(*) AS n FROM dbo.Tickets')
    await wrapper.find('form').trigger('submit')
    await flushPromises()

    expect(saveSavedQuery).toHaveBeenCalledWith(
      expect.objectContaining({
        title: 'Saldos diarios',
        group_name: 'Auditoría',
        tags: ['ejemplo', 'diario'],
      })
    )
    expect(wrapper.text()).toContain('Saldos diarios')

    // Open import modal and import JSON
    await wrapper.find('[data-testid="query-import-lib-btn"]').trigger('click')
    await wrapper.find('[data-testid="query-import-textarea"]').setValue('[{"title":"Consulta Importada","sql_text":"SELECT 1"}]')
    await wrapper.find('[data-testid="query-import-apply-btn"]').trigger('click')
    await flushPromises()

    expect(importSavedQueriesJSON).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="saved-query-item-sq-imp"]').text()).toContain('Consulta Importada')
  })
})
