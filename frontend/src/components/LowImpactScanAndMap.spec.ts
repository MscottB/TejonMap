import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import MapContextMenu, { type ContextMenuSection } from './MapContextMenu.vue'
import ScanOptionsModal from './ScanOptionsModal.vue'
import ServerScanStatusPanel from './ServerScanStatusPanel.vue'
import { resetApiOverride, setApiOverride, type ServerView, type TejonApi } from '../types/api'
import { layoutGraphWithDagre } from '../utils/graphLayout'

const sampleServer: ServerView = {
  id: 'srv-147',
  name: 'SQL-147',
  engine: 'mssql',
  engine_version: '11.0.3000.0',
  engine_major_version: 11,
  engine_edition: 'Standard',
  host: '10.0.0.147',
  port: 1433,
  instance_name: '',
  default_db: 'master',
  auth_mode: 'sql',
  username: 'tejonmap_ro',
  tls_mode: 'true',
  trust_server_cert: true,
  save_password: true,
  has_saved_password: true,
  ro_override_allowed: false,
  last_audit_status: 'green',
  last_audit_json: '',
  last_scanned_at: '2026-12-09T12:00:00Z',
  database_count: 2,
  scanning: false,
}

describe('Low-impact scan controls and Map large-DB UX', () => {
  it('ScanOptionsModal selects databases and emits StartScanRequest', async () => {
    setApiOverride({
      listServerDatabases: vi.fn().mockResolvedValue([
        { id: 'db-1', server_id: 'srv-147', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 10, metadata_json: '', last_seen_at: '' },
        { id: 'db-2', server_id: 'srv-147', name: 'VentasBI', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 5, metadata_json: '', last_seen_at: '' },
      ]),
    } as unknown as TejonApi)

    const wrapper = mount(ScanOptionsModal, {
      props: { open: false, server: sampleServer, ephemeralPassword: '' },
    })
    await wrapper.setProps({ open: true })
    await new Promise((r) => setTimeout(r, 0))
    await wrapper.vm.$nextTick()

    await wrapper.get('[data-testid="scan-scope-selected"]').setValue(true)
    await wrapper.get('[data-testid="scan-opts-db-search"]').setValue('ventas')
    const checkboxes = wrapper.findAll('input[type="checkbox"]')
    expect(checkboxes.length).toBeGreaterThan(0)
    await checkboxes[0]!.setValue(true)

    await wrapper.get('[data-testid="scan-opts-incremental"]').setValue(false)
    await wrapper.get('[data-testid="scan-opts-start-btn"]').trigger('click')

    const emitted = wrapper.emitted('start')
    expect(emitted).toBeTruthy()
    expect(emitted?.[0]?.[0]).toEqual({
      server_id: 'srv-147',
      ephemeral_password: '',
      load_profile: 'ultra_low',
      include_system_dbs: false,
      target_databases: ['VentasBI'],
      force_full_scan: true,
    })

    resetApiOverride()
  })

  it('ServerScanStatusPanel shows paused badge, live counters, and groups duplicate warnings', () => {
    const wrapper = mount(ServerScanStatusPanel, {
      props: {
        server: { ...sampleServer, scanning: true },
        scanProgress: {
          scan_run_id: 'r1',
          server_id: 'srv-147',
          phase: 'database',
          database: 'CoreERP',
          current: 10,
          total: 105,
          percent: 18,
          message: 'Escaneo en pausa (10/105 bases)',
          paused: true,
          load_profile: 'ultra_low',
          objects_so_far: 320,
          routines_so_far: 85,
          unchanged_count: 6,
        },
        scanWarnings: [
          { scan_run_id: 'r1', server_id: 'srv-147', database: 'DB1', warning: 'Missing VIEW DEFINITION' },
          { scan_run_id: 'r1', server_id: 'srv-147', database: 'DB2', warning: 'Missing VIEW DEFINITION' },
          { scan_run_id: 'r1', server_id: 'srv-147', database: 'DB3', warning: 'Missing VIEW DEFINITION' },
        ],
      },
    })

    expect(wrapper.find('[data-testid="scan-paused-badge"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('320')
    expect(wrapper.text()).toContain('×3')
  })

  it('MapContextMenu renders quick search for >8 scrollable items and filters live', async () => {
    const items = Array.from({ length: 12 }, (_, idx) => ({
      id: `db-${idx}`,
      label: idx === 7 ? 'ZONA_INDUSTRIAL' : `AppDB_${idx}`,
      sublabel: 'Nivel 2 →',
      tone: 'primary' as const,
      onSelect: vi.fn(),
    }))
    const sections: ContextMenuSection[] = [
      { title: 'Abrir base de datos (Nivel 2)', scrollable: true, items },
    ]
    const wrapper = mount(MapContextMenu, {
      props: {
        open: true,
        x: 100,
        y: 100,
        title: 'SQL-147',
        subtitle: 'SERVER · MSSQL',
        sections,
      },
    })

    const searchInput = wrapper.find('[data-testid="ctx-menu-search"]')
    expect(searchInput.exists()).toBe(true)
    await searchInput.setValue('zona')

    const buttons = wrapper.findAll('button[role="menuitem"]')
    expect(buttons).toHaveLength(1)
    expect(buttons[0]?.text()).toContain('ZONA_INDUSTRIAL')
  })

  it('layoutGraphWithDagre uses fast grid fallback above 120 connected nodes without freezing', () => {
    const nodes = [
      { id: 'db-hub', type: 'database', label: 'MegaDB', engine: 'mssql', provenance: 'catalog', data: {} },
      ...Array.from({ length: 130 }, (_, i) => ({
        id: `rt-${i}`,
        type: 'routine',
        label: `dbo.sp_${i}`,
        engine: 'mssql',
        provenance: 'catalog',
        data: {},
      })),
    ]
    const edges = Array.from({ length: 130 }, (_, i) => ({
      id: `e-${i}`,
      source: 'db-hub',
      target: `rt-${i}`,
      label: 'contains',
      provenance: 'catalog',
      dashed: false,
      data: {},
    }))

    const laidOut = layoutGraphWithDagre({ level: 2, nodes, edges }, { direction: 'LR' })
    expect(laidOut.nodes).toHaveLength(131)
    const hub = laidOut.nodes.find((n) => n.id === 'db-hub')
    expect(hub?.position).toEqual({ x: 24, y: 24 })
  })

  it('ScanOptionsModal prioritizes failed DBs, includes missing catalog DBs, and preselects initialSelectedDatabases', async () => {
    setApiOverride({
      listServerDatabases: vi.fn().mockResolvedValue([
        { id: 'db-1', server_id: 'srv-147', name: 'CoreERP', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 10, metadata_json: '', last_seen_at: '' },
        { id: 'db-2', server_id: 'srv-147', name: 'GCOV_Programacion', state: 'ONLINE', accessible: true, owner: 'sa', collation: '', size_mb: 5, metadata_json: '', last_seen_at: '' },
      ]),
    } as unknown as TejonApi)

    const wrapper = mount(ScanOptionsModal, {
      props: {
        open: false,
        server: sampleServer,
        ephemeralPassword: '',
        failedDatabases: ['GAO_DAVTEGANTT', 'GCOV_Programacion'],
        initialSelectedDatabases: ['GAO_DAVTEGANTT'],
      },
    })
    await wrapper.setProps({ open: true })
    await new Promise((r) => setTimeout(r, 0))
    await wrapper.vm.$nextTick()

    // Opened preselected in 'selected' mode with incremental off.
    expect((wrapper.get('[data-testid="scan-scope-selected"]').element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.get('[data-testid="scan-opts-incremental"]').element as HTMLInputElement).checked).toBe(false)

    // Failed DBs appear at top of the list even when absent from catalog.
    const labels = wrapper.findAll('label').map((l) => l.text())
    const dbRowsText = labels.filter((txt) => txt.includes('GAO_DAVTEGANTT') || txt.includes('GCOV_Programacion') || txt.includes('CoreERP'))
    expect(dbRowsText[0]).toContain('GAO_DAVTEGANTT')
    expect(dbRowsText[1]).toContain('GCOV_Programacion')
    expect(dbRowsText[2]).toContain('CoreERP')

    const failedBtn = wrapper.find('[data-testid="scan-opts-select-failed"]')
    expect(failedBtn.exists()).toBe(true)
    await failedBtn.trigger('click')
    await wrapper.get('[data-testid="scan-opts-start-btn"]').trigger('click')

    const emitted = wrapper.emitted('start')
    expect(emitted?.[0]?.[0]).toEqual({
      server_id: 'srv-147',
      ephemeral_password: '',
      load_profile: 'ultra_low',
      include_system_dbs: false,
      target_databases: ['GAO_DAVTEGANTT', 'GCOV_Programacion'],
      force_full_scan: true,
    })

    resetApiOverride()
  })
})
