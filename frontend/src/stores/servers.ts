import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  api,
  type AuditReport,
  type SaveServerRequest,
  type ScanDoneEvent,
  type ScanProgressEvent,
  type ScanWarningEvent,
  type ServerView,
  type UnsubscribeFn,
} from '../types/api'

function parseAuditJSON(raw: string): AuditReport | null {
  if (!raw || !raw.trim()) return null
  try {
    return JSON.parse(raw) as AuditReport
  } catch {
    return null
  }
}

export const useServersStore = defineStore('servers', () => {
  const servers = ref<ServerView[]>([])
  const loading = ref(false)
  const error = ref<string | null>(null)
  const busyServerIds = ref<Record<string, boolean>>({})
  const auditReports = ref<Record<string, AuditReport>>({})
  const roScripts = ref<Record<string, string>>({})
  const scanProgress = ref<Record<string, ScanProgressEvent>>({})
  const scanWarnings = ref<Record<string, ScanWarningEvent[]>>({})
  const lastScanDone = ref<Record<string, ScanDoneEvent>>({})

  let unsubs: UnsubscribeFn[] = []

  function bindScanEvents(): void {
    if (unsubs.length > 0) return

    unsubs = [
      api.eventsOn<ScanProgressEvent>('scan:progress', (evt) => {
        if (!evt?.server_id) return
        scanProgress.value = { ...scanProgress.value, [evt.server_id]: evt }
        servers.value = servers.value.map((s) =>
          s.id === evt.server_id ? { ...s, scanning: evt.phase !== 'done' } : s
        )
      }),
      api.eventsOn<ScanWarningEvent>('scan:warning', (evt) => {
        if (!evt?.server_id) return
        const prev = scanWarnings.value[evt.server_id] ?? []
        scanWarnings.value = {
          ...scanWarnings.value,
          [evt.server_id]: [...prev, evt],
        }
      }),
      api.eventsOn<ScanDoneEvent>('scan:done', (evt) => {
        if (!evt?.server_id) return
        lastScanDone.value = { ...lastScanDone.value, [evt.server_id]: evt }
        servers.value = servers.value.map((s) =>
          s.id === evt.server_id ? { ...s, scanning: false } : s
        )
        void fetchServers()
      }),
    ]
  }

  function unbindScanEvents(): void {
    for (const unsub of unsubs) {
      unsub()
    }
    unsubs = []
  }

  function setBusy(id: string, value: boolean): void {
    busyServerIds.value = { ...busyServerIds.value, [id]: value }
  }

  function hydrateAuditCaches(list: ServerView[]): void {
    const nextReports = { ...auditReports.value }
    const nextScripts = { ...roScripts.value }
    for (const srv of list) {
      if (!srv.last_audit_json || srv.last_audit_status === '') {
        delete nextReports[srv.id]
        delete nextScripts[srv.id]
        continue
      }
      const parsed = parseAuditJSON(srv.last_audit_json)
      if (parsed) {
        nextReports[srv.id] = parsed
        if (parsed.recommended_ro_script && !nextScripts[srv.id]) {
          nextScripts[srv.id] = parsed.recommended_ro_script
        }
      } else {
        delete nextReports[srv.id]
      }
    }
    auditReports.value = nextReports
    roScripts.value = nextScripts
  }

  async function fetchServers(): Promise<void> {
    loading.value = true
    error.value = null
    try {
      const list = (await api.listServers()) ?? []
      servers.value = list
      hydrateAuditCaches(list)
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      loading.value = false
    }
  }

  async function saveServer(req: SaveServerRequest): Promise<ServerView> {
    error.value = null
    const saved = await api.saveServer(req)
    const exists = servers.value.some((s) => s.id === saved.id)
    servers.value = exists
      ? servers.value.map((s) => (s.id === saved.id ? saved : s))
      : [...servers.value, saved]
    hydrateAuditCaches([saved])
    return saved
  }

  async function deleteServer(id: string): Promise<void> {
    error.value = null
    setBusy(id, true)
    try {
      await api.deleteServer(id)
      servers.value = servers.value.filter((s) => s.id !== id)
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      setBusy(id, false)
    }
  }

  async function testAndAuditServer(id: string, ephemeralPassword = ''): Promise<AuditReport> {
    error.value = null
    setBusy(id, true)
    try {
      const report = await api.testAndAuditServer(id, ephemeralPassword)
      auditReports.value = { ...auditReports.value, [id]: report }
      if (report.recommended_ro_script) {
        roScripts.value = { ...roScripts.value, [id]: report.recommended_ro_script }
      }
      await fetchServers()
      return report
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      setBusy(id, false)
    }
  }

  async function fetchReadOnlyScript(id: string): Promise<string> {
    const script = await api.getReadOnlyScript(id)
    roScripts.value = { ...roScripts.value, [id]: script }
    return script
  }

  async function toggleROOverride(srv: ServerView, allowed: boolean): Promise<ServerView> {
    return saveServer({
      id: srv.id,
      name: srv.name,
      engine: srv.engine,
      host: srv.host,
      port: srv.port,
      instance_name: srv.instance_name,
      default_db: srv.default_db,
      auth_mode: srv.auth_mode,
      username: srv.username,
      password: '',
      tls_mode: srv.tls_mode,
      trust_server_cert: srv.trust_server_cert,
      save_password: srv.save_password,
      ro_override_allowed: allowed,
    })
  }

  async function startScan(id: string, ephemeralPassword = ''): Promise<string> {
    error.value = null
    scanWarnings.value = { ...scanWarnings.value, [id]: [] }
    try {
      const scanRunId = await api.startScan(id, ephemeralPassword)
      servers.value = servers.value.map((s) => (s.id === id ? { ...s, scanning: true } : s))
      return scanRunId
    } catch (err) {
      void fetchServers()
      throw err
    }
  }

  async function cancelScan(id: string): Promise<void> {
    error.value = null
    await api.cancelScan(id)
  }

  return {
    servers,
    loading,
    error,
    busyServerIds,
    auditReports,
    roScripts,
    scanProgress,
    scanWarnings,
    lastScanDone,
    bindScanEvents,
    unbindScanEvents,
    fetchServers,
    saveServer,
    deleteServer,
    testAndAuditServer,
    fetchReadOnlyScript,
    toggleROOverride,
    startScan,
    cancelScan,
  }
})
