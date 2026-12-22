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
})
