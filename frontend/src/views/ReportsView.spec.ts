import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetI18nForTests, setLocale } from '../i18n'
import { resetApiOverride, setApiOverride, type TejonApi } from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'
import ReportsView from './ReportsView.vue'

describe('ReportsView', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    resetI18nForTests()
    setLocale('es')
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
    resetApiOverride()
    resetI18nForTests()
    vi.restoreAllMocks()
  })

  function buildMockApi(enforced = false): {
    api: Partial<TejonApi>
    previewSpy: ReturnType<typeof vi.fn>
    generateSpy: ReturnType<typeof vi.fn>
    saveSpy: ReturnType<typeof vi.fn>
  } {
    const previewSpy = vi.fn().mockResolvedValue({
      scope_label: 'Todo el espacio de trabajo',
      preview_limit: 100,
      summary: {
        servers_count: 1,
        databases_count: 2,
        tables_count: 10,
        total_size_mb: 1536,
        data_mb: 1000,
        index_mb: 200,
        log_mb: 236,
        free_mb: 100,
        identified_db_count: 1,
        identified_size_mb: 1024,
        unmapped_db_count: 1,
        unmapped_size_mb: 512,
        cleanup_candidate_count: 1,
        cleanup_candidate_mb: 512,
        reclaimable_free_and_log_mb: 100,
        blocker_count: 1,
        redacted: enforced,
        policy_forced_redaction: enforced,
        generated_at: '2026-12-22T12:00:00Z',
      },
      data: {
        databases: [
          {
            server_id: 'srv-1',
            server_name: enforced ? 'HOST_01' : 'SQL-PROD-01',
            engine: 'mssql',
            engine_version: '16.0',
            database_id: 'db-1',
            database_name: 'ERP_Core',
            state: 'ONLINE',
            operational_status: 'active',
            applications: 'Portal',
            owner: 'sa',
            description: 'Core ERP',
            size_mb: 1024,
            data_mb: 700,
            index_mb: 124,
            log_mb: 150,
            free_mb: 50,
            objects_count: 10,
            views_count: 2,
            routines_count: 5,
            read_ops: 100,
            write_ops: 20,
            last_activity_at: '2026-12-22T11:00:00Z',
            active_sessions: 3,
            last_scanned_at: '2026-12-22T11:00:00Z',
            is_favorite: true,
          },
        ],
        top_tables: [],
        blockers: [],
        dependencies: [],
        accounts: [],
        cleanup: [],
        total_databases: 1,
        total_top_tables: 0,
        total_blockers: 0,
        total_dependencies: 0,
        total_accounts: 0,
        total_cleanup: 0,
      },
    })
    const generateSpy = vi.fn().mockImplementation(async (req) => ({
      format: req.branding.format,
      content:
        req.branding.format === 'html'
          ? '<!DOCTYPE html><html><body><img src="data:image/png;base64,AAA" /><h1>Report</h1></body></html>'
          : req.branding.format === 'csv'
            ? '\uFEFFDatabase,Size_MB\r\nERP_Core,1024.0000\r\n'
            : '# Report\n',
      suggested_filename: `tejonmap-report.${req.branding.format === 'markdown' ? 'md' : req.branding.format}`,
      byte_size: 40,
      summary: {
        servers_count: 1,
        databases_count: 2,
        tables_count: 10,
        total_size_mb: 1536,
        data_mb: 1000,
        index_mb: 200,
        log_mb: 236,
        free_mb: 100,
        identified_db_count: 1,
        identified_size_mb: 1024,
        unmapped_db_count: 1,
        unmapped_size_mb: 512,
        cleanup_candidate_count: 1,
        cleanup_candidate_mb: 512,
        reclaimable_free_and_log_mb: 100,
        blocker_count: 1,
        redacted: req.branding.redact_hosts,
        policy_forced_redaction: enforced,
        generated_at: '2026-12-22T12:00:00Z',
      },
    }))
    const saveSpy = vi.fn().mockResolvedValue('C:/exports/report.html')

    return {
      previewSpy,
      generateSpy,
      saveSpy,
      api: {
        getReportCatalogMeta: vi.fn().mockResolvedValue({
          servers: [{ id: 'srv-1', name: 'SQL-PROD-01', engine: 'mssql', database_count: 2, total_size_mb: 1536 }],
          databases: [
            {
              id: 'db-1', server_id: 'srv-1', server_name: 'SQL-PROD-01', engine: 'mssql', name: 'ERP_Core',
              state: 'ONLINE', operational_status: 'active', size_mb: 1024, has_app: true, app_names: 'Portal',
              is_favorite: true, is_system: false,
            },
            {
              id: 'db-2', server_id: 'srv-1', server_name: 'SQL-PROD-01', engine: 'mssql', name: 'OldDB',
              state: 'ONLINE', operational_status: 'deprecated', size_mb: 512, has_app: false, app_names: '',
              is_favorite: false, is_system: false,
            },
          ],
          applications: [{ id: 'app-1', name: 'Portal', criticality: 'high', asset_count: 1 }],
          bookmark_groups: ['Port Q1'],
          workspace_name: 'Default',
          enforce_host_redaction: enforced,
        }),
        previewCustomReport: previewSpy,
        generateCustomReport: generateSpy,
        saveTextExportFile: saveSpy,
      },
    }
  }

  it('switches templates, picks DBs and columns, toggles logo, renders HTML iframe and exports', async () => {
    const { api, previewSpy, generateSpy, saveSpy } = buildMockApi(false)
    setApiOverride({ ...createFallbackMockApi(), ...api })

    const wrapper = mount(ReportsView)
    await flushPromises()
    expect(previewSpy).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('ERP_Core')

    // Switch template to migration
    await wrapper.get('[data-testid="report-tpl-migration"]').trigger('click')
    vi.advanceTimersByTime(220)
    await flushPromises()
    expect(previewSpy.mock.calls.at(-1)?.[0].template).toBe('migration')

    // Granular database selection + column toggle + hide logo
    await wrapper.get('[data-testid="report-scope-databases"]').trigger('click')
    await wrapper.get('[data-testid="report-db-db-1"]').setValue(true)
    await wrapper.get('[data-testid="report-col-owner"]').setValue(true)
    await wrapper.get('[data-testid="report-include-logo"]').setValue(false)
    vi.advanceTimersByTime(220)
    await flushPromises()
    const lastReq = previewSpy.mock.calls.at(-1)?.[0]
    expect(lastReq.scope.mode).toBe('databases')
    expect(lastReq.scope.database_ids).toEqual(['db-1'])
    expect(lastReq.branding.include_logo).toBe(false)
    expect(lastReq.template).toBe('custom')

    // Switch to Document HTML view tab
    await wrapper.get('[data-testid="report-tab-document"]').trigger('click')
    await flushPromises()
    const iframe = wrapper.get('[data-testid="report-html-iframe"]')
    expect(iframe.attributes('srcdoc')).toContain('data:image/png;base64,AAA')
    expect(iframe.attributes('sandbox')).not.toContain('allow-scripts')

    // Save HTML, CSV, Markdown
    await wrapper.get('[data-testid="report-save-html"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="report-save-csv"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="report-save-md"]').trigger('click')
    await flushPromises()
    expect(saveSpy).toHaveBeenCalledTimes(3)
    expect(generateSpy).toHaveBeenCalled()
  })

  it('locks host redaction ON under enterprise policy and surfaces clipboard errors', async () => {
    const { api } = buildMockApi(true)
    setApiOverride({ ...createFallbackMockApi(), ...api })
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: vi.fn().mockRejectedValue(new Error('denied')) },
    })

    const wrapper = mount(ReportsView)
    await flushPromises()

    const redact = wrapper.get('[data-testid="report-redact-hosts"]').element as HTMLInputElement
    expect(redact.checked).toBe(true)
    expect(redact.disabled).toBe(true)

    await wrapper.get('[data-testid="report-copy-md"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('No se pudo copiar al portapapeles')
  })

  it('supports min_inactive_days, access risks, failing jobs, and report presets CRUD', async () => {
    const { api, previewSpy } = buildMockApi(false)
    previewSpy.mockResolvedValue({
      scope_label: 'Todo el espacio de trabajo · Sin uso ≥ 90 d',
      preview_limit: 100,
      summary: {
        servers_count: 1,
        databases_count: 1,
        tables_count: 2,
        total_size_mb: 512,
        data_mb: 400,
        index_mb: 62,
        log_mb: 50,
        free_mb: 0,
        identified_db_count: 0,
        identified_size_mb: 0,
        unmapped_db_count: 1,
        unmapped_size_mb: 512,
        cleanup_candidate_count: 1,
        cleanup_candidate_mb: 512,
        reclaimable_free_and_log_mb: 0,
        blocker_count: 0,
        idle_db_count: 1,
        access_risk_count: 1,
        failing_job_count: 1,
        redacted: false,
        policy_forced_redaction: false,
        generated_at: '2026-12-22T12:00:00Z',
      },
      data: {
        databases: [],
        top_tables: [],
        blockers: [],
        dependencies: [],
        accounts: [],
        access_risks: [
          {
            severity: 'high',
            risk_code: 'privileged_no_custodian',
            server_name: 'SQL-PROD-01',
            database_name: '',
            principal_name: 'ops_sa',
            principal_type: 'SQL_LOGIN',
            detail: 'Cuenta privilegiada sin responsable asignado',
            grant_count: 3,
            deny_count: 0,
            custodian: '',
          },
        ],
        failing_jobs: [
          {
            server_name: 'SQL-PROD-01',
            job_name: 'ETL_Nightly',
            enabled: true,
            run_count: 10,
            fail_count: 2,
            fail_rate_pct: 20,
            last_run_at: '2026-12-22 02:00:00',
            last_failed_at: '2026-12-22 02:00:00',
            last_status: 'failed',
            last_error: 'Timeout expired',
          },
        ],
        cleanup: [],
        total_databases: 0,
        total_top_tables: 0,
        total_blockers: 0,
        total_dependencies: 0,
        total_accounts: 0,
        total_access_risks: 1,
        total_failing_jobs: 1,
        total_cleanup: 0,
      },
    })
    const savePresetSpy = vi.fn().mockImplementation(async (req) => ({
      id: 'rp-1',
      name: req.name,
      description: req.description ?? '',
      config_json: JSON.stringify(req.config),
      created_at: '2026-12-22T12:00:00Z',
      updated_at: '2026-12-22T12:00:00Z',
    }))
    const deletePresetSpy = vi.fn().mockResolvedValue(undefined)
    setApiOverride({
      ...createFallbackMockApi(),
      ...api,
      listReportPresets: vi.fn().mockResolvedValue([]),
      saveReportPreset: savePresetSpy,
      deleteReportPreset: deletePresetSpy,
    })

    const wrapper = mount(ReportsView)
    await flushPromises()

    await wrapper.get('[data-testid="report-min-inactive-days"]').setValue('90')
    await wrapper.get('[data-testid="report-sec-access-risks"]').setValue(true)
    await wrapper.get('[data-testid="report-sec-failing-jobs"]').setValue(true)
    vi.advanceTimersByTime(220)
    await flushPromises()

    const lastReq = previewSpy.mock.calls.at(-1)?.[0]
    expect(lastReq.scope.min_inactive_days).toBe(90)
    expect(lastReq.sections.access_risks).toBe(true)
    expect(lastReq.sections.failing_jobs).toBe(true)
    expect(wrapper.get('[data-testid="report-preview-access-risks"]').text()).toContain('ops_sa')
    expect(wrapper.get('[data-testid="report-preview-failing-jobs"]').text()).toContain('ETL_Nightly')
    const csvOpts = wrapper.findAll('[data-testid="report-csv-target"] option').map((o) => o.attributes('value'))
    expect(csvOpts).toContain('access_risks')
    expect(csvOpts).toContain('failing_jobs')

    // Save preset
    await wrapper.get('[data-testid="report-preset-toggle-save"]').trigger('click')
    await wrapper.get('[data-testid="report-preset-name"]').setValue('Limpieza 90d')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(savePresetSpy).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="report-preset-item-rp-1"]').text()).toContain('Limpieza 90d')

    // Delete preset with confirmation dialog
    await wrapper.get('[data-testid="report-preset-delete-rp-1"]').trigger('click')
    await flushPromises()
    await wrapper.get('[data-testid="report-preset-delete-confirm"]').trigger('click')
    await flushPromises()
    expect(deletePresetSpy).toHaveBeenCalledWith('rp-1')
    expect(wrapper.find('[data-testid="report-preset-item-rp-1"]').exists()).toBe(false)
  })

  it('supports multi-server DB scope filtering, separate IP/port/instance columns, default last_use, and column tooltips', async () => {
    const { api, previewSpy } = buildMockApi(false)
    previewSpy.mockResolvedValue({
      scope_label: 'Todo el espacio de trabajo',
      preview_limit: 100,
      summary: {
        servers_count: 2,
        databases_count: 3,
        tables_count: 10,
        total_size_mb: 1792,
        data_mb: 1200,
        index_mb: 256,
        log_mb: 236,
        free_mb: 100,
        identified_db_count: 1,
        identified_size_mb: 1024,
        unmapped_db_count: 2,
        unmapped_size_mb: 768,
        cleanup_candidate_count: 0,
        cleanup_candidate_mb: 0,
        reclaimable_free_and_log_mb: 0,
        blocker_count: 0,
        redacted: false,
        policy_forced_redaction: false,
        generated_at: '2026-12-22T12:00:00Z',
      },
      data: {
        databases: [
          {
            server_id: 'srv-1',
            server_name: 'SQL-PROD-01',
            server_host: '10.20.30.40',
            server_port: 1433,
            server_instance: 'CORPINST',
            engine: 'mssql',
            engine_version: '16.0',
            database_id: 'db-1',
            database_name: 'ERP_Core',
            state: 'ONLINE',
            operational_status: 'active',
            applications: 'Portal',
            owner: 'dbo',
            description: 'Core ERP',
            size_mb: 1024,
            data_mb: 600,
            index_mb: 120,
            log_mb: 204,
            free_mb: 100,
            objects_count: 10,
            views_count: 1,
            routines_count: 4,
            read_ops: 20,
            write_ops: 5,
            last_activity_at: '2026-12-21T10:00:00Z',
            active_sessions: 2,
            last_scanned_at: '2026-12-22T11:00:00Z',
            is_favorite: true,
          },
          {
            server_id: 'srv-2',
            server_name: 'PG-DWH-02',
            server_host: '10.20.30.50',
            server_port: 5432,
            server_instance: '',
            engine: 'postgres',
            engine_version: '16.2',
            database_id: 'db-3',
            database_name: 'analytics_dwh',
            state: 'ONLINE',
            operational_status: 'active',
            applications: '',
            owner: 'postgres',
            description: '',
            size_mb: 256,
            data_mb: 200,
            index_mb: 56,
            log_mb: 0,
            free_mb: 0,
            objects_count: 5,
            views_count: 0,
            routines_count: 2,
            read_ops: 0,
            write_ops: 0,
            last_activity_at: '',
            active_sessions: 0,
            last_scanned_at: '2026-12-22T11:00:00Z',
            is_favorite: false,
          },
        ],
        top_tables: [],
        blockers: [],
        dependencies: [],
        accounts: [],
        cleanup: [],
        total_databases: 2,
        total_top_tables: 0,
        total_blockers: 0,
        total_dependencies: 0,
        total_accounts: 0,
        total_cleanup: 0,
      },
    })
    setApiOverride({
      ...createFallbackMockApi(),
      ...api,
      getReportCatalogMeta: vi.fn().mockResolvedValue({
        servers: [
          { id: 'srv-1', name: 'SQL-PROD-01', host: '10.20.30.40', port: 1433, instance_name: 'CORPINST', engine: 'mssql', database_count: 2, total_size_mb: 1536 },
          { id: 'srv-2', name: 'PG-DWH-02', host: '10.20.30.50', port: 5432, engine: 'postgres', database_count: 1, total_size_mb: 256 },
        ],
        databases: [
          {
            id: 'db-1', server_id: 'srv-1', server_name: 'SQL-PROD-01', server_host: '10.20.30.40', engine: 'mssql', name: 'ERP_Core',
            state: 'ONLINE', operational_status: 'active', size_mb: 1024, has_app: true, app_names: 'Portal', is_favorite: true, is_system: false,
          },
          {
            id: 'db-2', server_id: 'srv-1', server_name: 'SQL-PROD-01', server_host: '10.20.30.40', engine: 'mssql', name: 'OldDB',
            state: 'ONLINE', operational_status: 'deprecated', size_mb: 512, has_app: false, app_names: '', is_favorite: false, is_system: false,
          },
          {
            id: 'db-3', server_id: 'srv-2', server_name: 'PG-DWH-02', server_host: '10.20.30.50', engine: 'postgres', name: 'analytics_dwh',
            state: 'ONLINE', operational_status: 'active', size_mb: 256, has_app: false, app_names: '', is_favorite: false, is_system: false,
          },
        ],
        applications: [],
        bookmark_groups: [],
        workspace_name: 'Default',
        enforce_host_redaction: false,
      }),
      listReportPresets: vi.fn().mockResolvedValue([]),
    })

    const wrapper = mount(ReportsView)
    await flushPromises()

    // Default Master Inventory includes last_use, clearer Reads/Writes label, and tooltips on Rutinas & Sesiones.
    const initialReq = previewSpy.mock.calls[0]?.[0]
    expect(initialReq.sections.inventory_columns).toContain('last_use')
    const headers = wrapper.findAll('thead th')
    expect(headers.some((th) => th.text().includes('Lecturas / Escrituras'))).toBe(true)
    const routinesTh = headers.find((th) => th.text().includes('Rutinas'))
    const sessionsTh = headers.find((th) => th.text().includes('Sesiones'))
    expect(routinesTh?.attributes('title')).toContain('procedimientos almacenados')
    expect(sessionsTh?.attributes('title')).toContain('Conexiones activas')

    // Pick srv-1 in Servers mode and refine down to exact DBs from that server, then combine with srv-2.
    await wrapper.get('[data-testid="report-scope-servers"]').trigger('click')
    await wrapper.get('[data-testid="report-srv-srv-1"]').setValue(true)
    await wrapper.get('[data-testid="report-servers-refine-dbs"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="report-db-db-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="report-db-db-3"]').exists()).toBe(false)
    await wrapper.get('[data-testid="report-db-db-1"]').setValue(true)

    await wrapper.get('[data-testid="report-db-srv-filter-srv-2"]').trigger('click')
    expect(wrapper.find('[data-testid="report-db-db-3"]').exists()).toBe(true)
    await wrapper.get('[data-testid="report-db-db-3"]').setValue(true)
    await wrapper.get('[data-testid="report-db-srv-filter-all"]').trigger('click')
    expect(wrapper.find('[data-testid="report-db-db-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="report-db-db-3"]').exists()).toBe(true)

    // Enable separate Host/IP, Port, and Instance columns.
    await wrapper.get('[data-testid="report-col-server_host"]').setValue(true)
    await wrapper.get('[data-testid="report-col-server_port"]').setValue(true)
    await wrapper.get('[data-testid="report-col-server_instance"]').setValue(true)
    vi.advanceTimersByTime(220)
    await flushPromises()

    const lastReq = previewSpy.mock.calls.at(-1)?.[0]
    expect(lastReq.scope.mode).toBe('databases')
    expect(lastReq.scope.database_ids).toEqual(['db-1', 'db-3'])
    expect(lastReq.sections.inventory_columns).toEqual(expect.arrayContaining(['server_host', 'server_port', 'server_instance']))
    const txt = wrapper.text()
    expect(txt).toContain('10.20.30.40')
    expect(txt).toContain('1433')
    expect(txt).toContain('CORPINST')
    expect(txt).toContain('10.20.30.50')
    expect(txt).toContain('5432')
  })

  it('supports configurable cleanup criteria, KPI storage breakdown, and resetting active scope filters', async () => {
    const { api, previewSpy } = buildMockApi(false)
    setApiOverride({
      ...createFallbackMockApi(),
      ...api,
      listReportPresets: vi.fn().mockResolvedValue([]),
    })

    const wrapper = mount(ReportsView)
    await flushPromises()

    // KPI storage breakdown & reclaimable explanation tooltip.
    const breakdown = wrapper.get('[data-testid="report-kpi-total-breakdown"]').text()
    expect(breakdown).toContain('Datos')
    expect(breakdown).toContain('Índices')
    expect(breakdown).toContain('Log')
    expect(breakdown).toContain('Libre')
    expect(wrapper.get('[data-testid="report-kpi-reclaimable"]').attributes('title')).toContain('Log − (Datos + Índices)')

    // Cleanup template exposes configurable cleanup criteria.
    await wrapper.get('[data-testid="report-tpl-cleanup"]').trigger('click')
    await wrapper.get('[data-testid="report-cleanup-unmapped"]').setValue(true)
    await wrapper.get('[data-testid="report-cleanup-idle-days"]').setValue('90')
    await wrapper.get('[data-testid="report-cleanup-min-mb"]').setValue('100')
    vi.advanceTimersByTime(220)
    await flushPromises()

    const afterCrit = previewSpy.mock.calls.at(-1)?.[0]
    expect(afterCrit.sections.cleanup_criteria).toEqual({
      include_low_status: true,
      include_idle: true,
      idle_days: 90,
      include_unmapped: true,
      include_not_visible: true,
      include_high_space: true,
      min_reclaim_mb: 100,
    })

    // Secondary filter badge & reset button in scope section.
    expect(wrapper.find('[data-testid="report-scope-reset-filters"]').exists()).toBe(false)
    await wrapper.get('[data-testid="report-min-inactive-days"]').setValue('60')
    expect(wrapper.find('[data-testid="report-scope-reset-filters"]').exists()).toBe(true)
    await wrapper.get('[data-testid="report-scope-reset-filters"]').trigger('click')
    vi.advanceTimersByTime(220)
    await flushPromises()

    expect(wrapper.find('[data-testid="report-scope-reset-filters"]').exists()).toBe(false)
    expect(previewSpy.mock.calls.at(-1)?.[0].scope.min_inactive_days).toBe(0)
  })

  it('uses minmax(0,1fr) responsive layout, toggles full-width preview, and collapses config sections', async () => {
    const { api } = buildMockApi(false)
    setApiOverride({
      ...createFallbackMockApi(),
      ...api,
      listReportPresets: vi.fn().mockResolvedValue([]),
    })

    const wrapper = mount(ReportsView)
    await flushPromises()

    const grid = wrapper.get('[data-testid="reports-layout-grid"]')
    expect(grid.classes()).toContain('xl:grid-cols-[360px_minmax(0,1fr)]')
    expect(grid.classes()).not.toContain('lg:grid-cols-[340px_1fr]')

    const toggleBtn = wrapper.get('[data-testid="reports-toggle-config"]')
    expect(toggleBtn.text()).toContain('Ocultar configuración')
    await toggleBtn.trigger('click')
    expect(grid.classes()).toContain('xl:grid-cols-1')
    expect(toggleBtn.text()).toContain('Mostrar configuración')
    await toggleBtn.trigger('click')
    expect(grid.classes()).toContain('xl:grid-cols-[360px_minmax(0,1fr)]')

    const scopeToggle = wrapper.get('[data-testid="report-accordion-scope"]')
    expect(scopeToggle.attributes('aria-expanded')).toBe('true')
    await scopeToggle.trigger('click')
    expect(scopeToggle.attributes('aria-expanded')).toBe('false')
    await scopeToggle.trigger('click')
    expect(scopeToggle.attributes('aria-expanded')).toBe('true')
  })

  it('supports selectable KPIs, top table columns, inline glossary, selective export, 1-click section export, and translated status/tables', async () => {
    const { api, previewSpy, generateSpy } = buildMockApi(false)
    previewSpy.mockResolvedValue({
      scope_label: 'Todo el espacio de trabajo',
      preview_limit: 100,
      summary: {
        servers_count: 1,
        databases_count: 1,
        tables_count: 2,
        total_size_mb: 512,
        data_mb: 400,
        index_mb: 62,
        log_mb: 50,
        free_mb: 10,
        identified_db_count: 1,
        identified_size_mb: 512,
        unmapped_db_count: 0,
        unmapped_size_mb: 0,
        cleanup_candidate_count: 1,
        cleanup_candidate_mb: 512,
        reclaimable_free_and_log_mb: 10,
        blocker_count: 1,
        idle_db_count: 0,
        access_risk_count: 1,
        failing_job_count: 1,
        redacted: false,
        policy_forced_redaction: false,
        generated_at: '2026-12-22T12:00:00Z',
      },
      data: {
        databases: [
          {
            server_id: 'srv-1',
            server_name: 'SQL-PROD-01',
            engine: 'mssql',
            engine_version: '16.0',
            database_id: 'db-1',
            database_name: 'ERP_Core',
            state: 'ONLINE',
            operational_status: 'active',
            applications: 'Portal',
            owner: 'dbo',
            description: '',
            size_mb: 512,
            data_mb: 400,
            index_mb: 62,
            log_mb: 50,
            free_mb: 10,
            objects_count: 2,
            views_count: 0,
            routines_count: 1,
            read_ops: 10,
            write_ops: 2,
            last_activity_at: '2026-12-22T10:00:00Z',
            active_sessions: 1,
            last_scanned_at: '2026-12-22T11:00:00Z',
            is_favorite: false,
          },
        ],
        top_tables: [
          {
            server_name: 'SQL-PROD-01',
            database_name: 'ERP_Core',
            schema_name: 'dbo',
            object_name: 'Invoices',
            object_type: 'table',
            row_estimate: 1000,
            total_mb: 120,
            data_mb: 80,
            index_mb: 20,
            lob_mb: 10,
            free_mb: 10,
            heavy_columns: 1,
            heavy_col_names: 'payload',
            max_pg_col_est_mb: 0,
          },
        ],
        blockers: [
          { severity: 'high', category: 'encrypted', server_name: 'SQL-PROD-01', database_name: 'ERP_Core', item_name: 'sp_Enc', detail: 'Encrypted', size_mb: 0 },
        ],
        dependencies: [
          { kind: 'shared_database', source_server: 'SQL-PROD-01', source_db: 'ERP_Core', source_item: 'ERP_Core', target_server: 'SQL-PROD-01', target_db: 'ERP_Core', target_detail: '2 apps' },
        ],
        accounts: [
          { server_name: 'SQL-PROD-01', database_name: 'ERP_Core', principal_name: 'app_ro', principal_type: 'SQL_USER', is_privileged: false, is_disabled: false, grant_count: 3, deny_count: 0, custodian: 'DBA' },
        ],
        access_risks: [
          { severity: 'high', risk_code: 'priv', server_name: 'SQL-PROD-01', database_name: '', principal_name: 'ops_sa', principal_type: 'SQL_LOGIN', detail: 'No custodian', grant_count: 5, deny_count: 0, custodian: '' },
        ],
        failing_jobs: [
          { server_name: 'SQL-PROD-01', job_name: 'ETL_Job', enabled: true, run_count: 5, fail_count: 1, fail_rate_pct: 20, last_run_at: '2026-12-22 02:00:00', last_failed_at: '2026-12-22 02:00:00', last_status: 'failed', last_error: 'Timeout' },
        ],
        cleanup: [
          { server_name: 'SQL-PROD-01', database_name: 'ERP_Core', status: 'deprecated', reason: 'estado:deprecated', inbound_refs: 0, size_mb: 512, free_mb: 10, excess_log_mb: 0, reclaimable_mb: 512, applications: 'Portal', days_since_activity: 40 },
        ],
        total_databases: 1,
        total_top_tables: 1,
        total_blockers: 1,
        total_dependencies: 1,
        total_accounts: 1,
        total_access_risks: 1,
        total_failing_jobs: 1,
        total_cleanup: 1,
      },
    })
    setApiOverride({
      ...createFallbackMockApi(),
      ...api,
      listReportPresets: vi.fn().mockResolvedValue([]),
    })

    const wrapper = mount(ReportsView)
    await flushPromises()

    // Translated operational_status in Inventory preview.
    const invRowText = wrapper.find('table tbody tr').text()
    expect(invRowText).toContain('Activa')
    expect(invRowText).not.toContain('active')

    // Enable Top Tables, Cleanup, and secondary sections to check tables & selective export.
    await wrapper.get('[data-testid="report-tpl-migration"]').trigger('click')
    await wrapper.get('[data-testid="report-sec-cleanup"]').setValue(true)
    await wrapper.get('[data-testid="report-sec-failing-jobs"]').setValue(true)
    vi.advanceTimersByTime(220)
    await flushPromises()

    // KPI selection hides unchecked KPI cards.
    await wrapper.get('[data-testid="report-kpi-opt-cleanup"]').setValue(false)
    expect(wrapper.find('[data-testid="report-kpi-reclaimable"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="report-kpi-cleanup"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="report-kpi-reclaimable"]').text()).toContain('Libre interno + Log > (Datos + Índ.)')

    // Top Tables column selection + renamed "Sin usar (interno)".
    const unusedLabel = wrapper.get('[data-testid="report-toptbl-col-unused"]').element.parentElement?.textContent ?? ''
    expect(unusedLabel).toContain('Sin usar (interno)')
    await wrapper.get('[data-testid="report-toptbl-col-lob"]').setValue(false)
    vi.advanceTimersByTime(220)
    await flushPromises()
    const topTblHeaders = wrapper.get('[data-testid="report-preview-top_tables"]').findAll('thead th').map((h) => h.text())
    expect(topTblHeaders.some((t) => t.includes('Sin usar (interno)'))).toBe(true)
    expect(topTblHeaders.some((t) => t.includes('LOB/TOAST'))).toBe(false)

    // Inline glossary toggle explains metrics.
    await wrapper.get('[data-testid="report-glossary-toggle"]').trigger('click')
    const glossaryText = wrapper.get('[data-testid="report-glossary-panel"]').text()
    expect(glossaryText).toContain('Sin usar (interno)')
    expect(glossaryText).toContain('Recuperable')
    expect(glossaryText).toContain('Libre / log excesivo')

    // Cleanup criteria summary visible above preview table and secondary sections render as tables.
    expect(wrapper.get('[data-testid="report-cleanup-criteria-summary"]').text()).toContain('Criterios aplicados')
    for (const sec of ['blockers', 'dependencies', 'accounts', 'access-risks', 'failing-jobs', 'cleanup']) {
      expect(wrapper.find(`[data-testid="report-preview-${sec}"] table thead`).exists()).toBe(true)
    }

    // Branding glossary toggle sets hide_glossary: true.
    const includeGloss = wrapper.get('[data-testid="report-include-glossary"]')
    expect((includeGloss.element as HTMLInputElement).checked).toBe(true)
    await includeGloss.setValue(false)
    vi.advanceTimersByTime(220)
    await flushPromises()
    expect(previewSpy.mock.calls.at(-1)?.[0].branding.hide_glossary).toBe(true)

    // Selective export popover filters exported sections without mutating screen selection.
    await wrapper.get('[data-testid="report-export-scope-btn"]').trigger('click')
    await wrapper.get('[data-testid="report-export-sec-top_tables"]').setValue(true)
    await wrapper.get('[data-testid="report-export-sec-database_inventory"]').setValue(false)
    await wrapper.get('[data-testid="report-save-html"]').trigger('click')
    await flushPromises()
    const exportedReq = generateSpy.mock.calls.at(-1)?.[0]
    expect(exportedReq.sections.top_tables).toBe(true)
    expect(exportedReq.sections.database_inventory).toBe(false)
    // Screen still shows database_inventory section.
    expect(wrapper.find('[data-testid="report-preview-database_inventory"]').exists()).toBe(true)

    // 1-click per-section export (HTML & CSV).
    await wrapper.get('[data-testid="report-only-top_tables-html"]').trigger('click')
    await flushPromises()
    const onlyHtmlReq = generateSpy.mock.calls.at(-1)?.[0]
    expect(onlyHtmlReq.sections.top_tables).toBe(true)
    expect(onlyHtmlReq.sections.database_inventory).toBe(false)
    expect(onlyHtmlReq.sections.cleanup_candidates).toBe(false)
    expect(onlyHtmlReq.sections.executive_kpis).toBe(false)

    await wrapper.get('[data-testid="report-only-top_tables-csv"]').trigger('click')
    await flushPromises()
    const onlyCsvReq = generateSpy.mock.calls.at(-1)?.[0]
    expect(onlyCsvReq.branding.format).toBe('csv')
    expect(onlyCsvReq.branding.csv_target).toBe('top_tables')
  })

  it('PR2 (G13/G15/G17): shows Not measured counts, incomplete banner, Cleanup active last_use, and keeps CSV target enabled', async () => {
    const generateSpy = vi.fn().mockResolvedValue({
      format: 'csv', content: 'x', suggested_filename: 'r.csv', byte_size: 1,
      summary: { servers_count: 1, databases_count: 2, tables_count: 0, total_size_mb: 0, data_mb: 0, index_mb: 0, log_mb: 0, free_mb: 0, identified_db_count: 0, identified_size_mb: 0, unmapped_db_count: 2, unmapped_size_mb: 0, cleanup_candidate_count: 1, cleanup_candidate_mb: 0, reclaimable_free_and_log_mb: 0, blocker_count: 1, idle_db_count: 0, access_risk_count: 0, failing_job_count: 0, redacted: false, policy_forced_redaction: false, generated_at: '2026-12-24T12:00:00Z' },
    })
    setApiOverride({
      ...createFallbackMockApi(),
      getReportCatalogMeta: vi.fn().mockResolvedValue({
        servers: [{ id: 'srv-1', name: 'PG-01', engine: 'postgres', database_count: 2, total_size_mb: 0, unmeasured_db_count: 2 }],
        databases: [{ id: 'db-1', server_id: 'srv-1', server_name: 'PG-01', engine: 'postgres', name: 'app', state: 'ONLINE', operational_status: 'active', size_mb: 0, size_measured: false, has_app: false, app_names: '', is_favorite: false, is_system: false }],
        applications: [],
        bookmark_groups: [],
        workspace_name: 'WS',
        enforce_host_redaction: false,
      }),
      listReportPresets: vi.fn().mockResolvedValue([]),
      previewCustomReport: vi.fn().mockResolvedValue({
        scope_label: 'Todo',
        preview_limit: 100,
        summary: {
          servers_count: 1,
          databases_count: 2,
          tables_count: 0,
          total_size_mb: 0,
          unmeasured_size_db_count: 2,
          data_mb: 0,
          index_mb: 0,
          log_mb: 0,
          free_mb: 0,
          identified_db_count: 0,
          identified_size_mb: 0,
          unmapped_db_count: 2,
          unmapped_size_mb: 0,
          cleanup_candidate_count: 1,
          cleanup_candidate_mb: 0,
          reclaimable_free_and_log_mb: 0,
          blocker_count: 1,
          idle_db_count: 0,
          access_risk_count: 0,
          failing_job_count: 0,
          redacted: false,
          policy_forced_redaction: false,
          incomplete_data: true,
          warnings: ['sessions unavailable (PG-01)'],
          generated_at: '2026-12-24T12:00:00Z',
        },
        data: {
          databases: [{
            server_id: 'srv-1', server_name: 'PG-01', engine: 'postgres', engine_version: '16',
            database_id: 'db-1', database_name: 'app', state: 'ONLINE', operational_status: 'active',
            applications: '', owner: '', description: '', size_mb: 0, size_measured: false,
            data_mb: 0, index_mb: 0, log_mb: 0, free_mb: 0, objects_count: 0, views_count: 0,
            routines_count: 0, read_ops: 0, write_ops: 0, last_activity_at: '', activity_verdict: 'active',
            days_since_activity: 0, inbound_refs: 0, active_sessions: 1, last_scanned_at: '2026-12-24T12:00:00Z',
            is_favorite: false,
          }],
          top_tables: [],
          blockers: [],
          dependencies: [],
          accounts: [],
          access_risks: [],
          failing_jobs: [],
          cleanup: [{
            server_name: 'PG-01', database_name: 'app', status: 'active', reason: 'test', inbound_refs: 0,
            size_mb: 0, size_measured: false, free_mb: 0, excess_log_mb: 0, reclaimable_mb: 0,
            applications: '', activity_verdict: 'active', last_activity_at: '', days_since_activity: 0,
          }],
          total_databases: 1,
          total_top_tables: 0,
          total_blockers: 0,
          total_dependencies: 0,
          total_accounts: 0,
          total_access_risks: 0,
          total_failing_jobs: 0,
          total_cleanup: 1,
        },
      }),
      generateCustomReport: generateSpy,
      saveTextExportFile: vi.fn().mockResolvedValue('C:/tmp/r.csv'),
    })

    const wrapper = mount(ReportsView, { global: { stubs: { teleport: true } } })
    await flushPromises()
    vi.advanceTimersByTime(220)
    await flushPromises()

    expect(wrapper.get('[data-testid="report-kpi-total_size"]').text()).toContain('Sin medir')
    expect(wrapper.get('[data-testid="report-kpi-unmeasured-count"]').text()).toContain('2 BD sin medir')
    expect(wrapper.get('[data-testid="report-incomplete-banner"]').text()).toContain('sessions unavailable (PG-01)')
    expect(wrapper.get('[data-testid="report-preview-database_inventory"]').text()).toContain('Activa')
    // Switch to cleanup template so cleanup preview is shown.
    await wrapper.get('[data-testid="report-sec-cleanup"]').setValue(true)
    await wrapper.get('[data-testid="report-sec-top_tables"]').setValue(true)
    vi.advanceTimersByTime(220)
    await flushPromises()
    expect(wrapper.get('[data-testid="report-preview-cleanup"]').text()).toContain('Activa')

    // Export scope omits top_tables, yet CSV target = top_tables must stay enabled!
    await wrapper.get('[data-testid="report-export-scope-btn"]').trigger('click')
    await wrapper.get('[data-testid="report-export-sec-top_tables"]').setValue(false)
    await wrapper.get('[data-testid="report-csv-target"]').setValue('top_tables')
    await wrapper.get('[data-testid="report-save-csv"]').trigger('click')
    await flushPromises()
    const csvReq = generateSpy.mock.calls.at(-1)?.[0]
    expect(csvReq.branding.format).toBe('csv')
    expect(csvReq.branding.csv_target).toBe('top_tables')
    expect(csvReq.sections.top_tables).toBe(true)
  })
})
