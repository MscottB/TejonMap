import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useContextBasketStore } from './contextBasket'
import { useServersStore } from './servers'
import {
  resetApiOverride,
  setApiOverride,
  type ScanDoneEvent,
  type ServerView,
  type TejonApi,
} from '../types/api'
import { createFallbackMockApi } from '../types/mockApi'

function makeServer(id: string, name: string): ServerView {
  return {
    id,
    name,
    engine: 'mssql',
    engine_version: '16.0',
    engine_major_version: 16,
    engine_edition: 'Standard',
    host: '10.0.0.1',
    port: 1433,
    instance_name: '',
    default_db: 'master',
    auth_mode: 'sql',
    username: 'tejon_ro',
    tls_mode: 'true',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    last_audit_status: 'green',
    last_audit_json: JSON.stringify({ status: 'green', issues: [], warnings: [], recommended_ro_script: '' }),
    last_scanned_at: '',
    database_count: 1,
    scanning: false,
  }
}

describe('useServersStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    setApiOverride(createFallbackMockApi())
  })

  afterEach(() => {
    resetApiOverride()
  })

  it('drops stale out-of-order fetchServers responses', async () => {
    let resolveSlow!: (list: ServerView[]) => void
    let resolveFast!: (list: ServerView[]) => void
    const listServers = vi
      .fn()
      .mockReturnValueOnce(new Promise<ServerView[]>((r) => { resolveSlow = r }))
      .mockReturnValueOnce(new Promise<ServerView[]>((r) => { resolveFast = r }))

    setApiOverride({ ...createFallbackMockApi(), listServers } as TejonApi)
    const store = useServersStore()

    const p1 = store.fetchServers()
    const p2 = store.fetchServers()

    resolveFast([makeServer('srv-fast', 'Fast Server')])
    await p2
    resolveSlow([makeServer('srv-slow', 'Stale Server')])
    await p1

    expect(store.servers.map((s) => s.id)).toEqual(['srv-fast'])
  })

  it('retains failed/cancelled lastScanDone, preserves prior status on failed startScan, bumps catalogVersion on edit, and clears entire basket on deleteServer', async () => {
    let onDone: ((evt: ScanDoneEvent) => void) | undefined
    const deleteServerApi = vi.fn().mockResolvedValue(undefined)
    const listServers = vi.fn().mockResolvedValue([makeServer('srv-1', 'Core')])
    const startScan = vi
      .fn()
      .mockResolvedValueOnce('run-1')
      .mockRejectedValueOnce(new Error('network down'))
    const saveServer = vi.fn().mockResolvedValue(makeServer('srv-1', 'Core Renamed'))
    setApiOverride({
      ...createFallbackMockApi(),
      listServers,
      saveServer,
      deleteServer: deleteServerApi,
      startScan,
      eventsOn: vi.fn().mockImplementation((name, cb) => {
        if (name === 'scan:done') onDone = cb as (evt: ScanDoneEvent) => void
        return () => {}
      }),
    } as TejonApi)

    const store = useServersStore()
    const basket = useContextBasketStore()
    store.bindScanEvents()
    await store.fetchServers()
    basket.addServers(['srv-1'], { 'srv-1': 'Core' })
    basket.addDatabases(['db-1'], { 'db-1': 'CoreDB' })
    basket.addObjects(['obj-1'], { 'obj-1': 'dbo.Orders' })

    const startVersion = store.catalogVersion
    await store.startScan('srv-1', '')
    store.scanProgress['srv-1'] = {
      scan_run_id: 'run-1',
      server_id: 'srv-1',
      phase: 'objects',
      current: 5,
      total: 10,
      percent: 50,
      message: 'Halfway',
    }

    onDone?.({
      scan_run_id: 'run-1',
      server_id: 'srv-1',
      status: 'failed',
      db_count: 0,
      object_count: 0,
      routine_count: 0,
      error_message: 'timeout mid-scan',
    })
    expect(store.scanProgress['srv-1']).toBeUndefined()
    expect(store.lastScanDone['srv-1']?.status).toBe('failed')
    expect(store.scanErrors['srv-1']).toBe('timeout mid-scan')
    expect(store.catalogVersion).toBe(startVersion)

    // Failed startScan must keep existing lastScanDone intact
    await expect(store.startScan('srv-1', '')).rejects.toThrow('network down')
    expect(store.lastScanDone['srv-1']?.status).toBe('failed')

    onDone?.({
      scan_run_id: 'run-2',
      server_id: 'srv-1',
      status: 'completed',
      db_count: 2,
      object_count: 10,
      routine_count: 3,
    })
    expect(store.lastScanDone['srv-1']?.status).toBe('completed')
    expect(store.scanErrors['srv-1']).toBeUndefined()
    expect(store.catalogVersion).toBe(startVersion + 1)

    // Editing an existing server bumps catalogVersion too
    await store.saveServer({
      id: 'srv-1',
      name: 'Core Renamed',
      engine: 'mssql',
      host: '10.0.0.10',
      port: 1433,
      instance_name: '',
      default_db: 'master',
      auth_mode: 'sql',
      username: 'ro',
      password: '',
      tls_mode: 'true',
      trust_server_cert: false,
      save_password: true,
      ro_override_allowed: false,
    })
    expect(store.catalogVersion).toBe(startVersion + 2)

    const delRes = await store.deleteServer('srv-1')
    expect(delRes.basketCleared).toBe(true)
    expect(store.servers).toHaveLength(0)
    expect(store.auditReports['srv-1']).toBeUndefined()
    expect(store.lastScanDone['srv-1']).toBeUndefined()
    expect(basket.totalCount).toBe(0)
    expect(store.catalogVersion).toBe(startVersion + 3)
  })
})
