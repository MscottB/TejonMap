import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  api,
  getApi,
  type AuditReport,
  type GrantAmberOverrideRequest,
  type SaveServerRequest,
  type ScanDoneEvent,
  type ScanProgressEvent,
  type ScanWarningEvent,
  type ServerView,
  type StartScanRequest,
  type UnsubscribeFn,
} from '../types/api'
import { useContextBasketStore } from './contextBasket'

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
  const scanErrors = ref<Record<string, string>>({})
  const catalogVersion = ref(0)
  const serverNotes = ref<Record<string, string>>({})
  const databaseNotes = ref<Record<string, string>>({})

  let unsubs: UnsubscribeFn[] = []
  let fetchSeq = 0
  let notesSeq = 0

  function firstLine(notes: string): string {
    for (const line of notes.split(/\r?\n/)) {
      const trimmed = line.trim()
      if (trimmed) return trimmed
    }
    return ''
  }

  async function refreshNotes(): Promise<void> {
    const client = getApi()
    if (typeof client.listAnnotations !== 'function') return
    const seq = ++notesSeq
    try {
      const list = (await client.listAnnotations('', '')) ?? []
      if (seq !== notesSeq) return
      const nextSrv: Record<string, string> = {}
      const srvHuman: Record<string, boolean> = {}
      const nextDB: Record<string, string> = {}
      const dbHuman: Record<string, boolean> = {}
      for (const ann of list) {
        const line = firstLine(ann.notes || '')
        if (!line) continue
        const kind = ann.target_kind.toLowerCase()
        const isHuman = ann.source !== 'ai_draft'
        if (kind === 'server') {
          if (isHuman || !srvHuman[ann.target_key]) {
            nextSrv[ann.target_key] = line
            if (isHuman) srvHuman[ann.target_key] = true
          }
        } else if (kind === 'database') {
          if (isHuman || !dbHuman[ann.target_key]) {
            nextDB[ann.target_key] = line
            if (isHuman) dbHuman[ann.target_key] = true
          }
        }
      }
      serverNotes.value = nextSrv
      databaseNotes.value = nextDB
    } catch {
      // Non-fatal in views that mock only core server endpoints
    }
  }

  function bumpCatalogVersion(): void {
    catalogVersion.value += 1
  }

  function resetForWorkspaceSwitch(): void {
    fetchSeq += 1
    notesSeq += 1
    servers.value = []
    error.value = null
    busyServerIds.value = {}
    auditReports.value = {}
    roScripts.value = {}
    scanProgress.value = {}
    scanWarnings.value = {}
    lastScanDone.value = {}
    scanErrors.value = {}
    serverNotes.value = {}
    databaseNotes.value = {}
  }

  function removeRecordKey<T>(map: Record<string, T>, id: string): Record<string, T> {
    if (!(id in map)) return map
    const next = { ...map }
    delete next[id]
    return next
  }

  function clearServerRuntimeCaches(id: string): void {
    busyServerIds.value = removeRecordKey(busyServerIds.value, id)
    auditReports.value = removeRecordKey(auditReports.value, id)
    roScripts.value = removeRecordKey(roScripts.value, id)
    scanProgress.value = removeRecordKey(scanProgress.value, id)
    scanWarnings.value = removeRecordKey(scanWarnings.value, id)
    lastScanDone.value = removeRecordKey(lastScanDone.value, id)
    scanErrors.value = removeRecordKey(scanErrors.value, id)
  }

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
        const srvId = evt.server_id
        scanProgress.value = removeRecordKey(scanProgress.value, srvId)
        lastScanDone.value = { ...lastScanDone.value, [srvId]: evt }
        if (evt.status === 'completed' || evt.status === 'partial') {
          scanErrors.value = removeRecordKey(scanErrors.value, srvId)
          bumpCatalogVersion()
        } else if (evt.error_message) {
          scanErrors.value = { ...scanErrors.value, [srvId]: evt.error_message }
        } else {
          scanErrors.value = removeRecordKey(scanErrors.value, srvId)
        }
        servers.value = servers.value.map((s) =>
          s.id === srvId ? { ...s, scanning: false } : s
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

  function hydrateAuditCaches(list: ServerView[], pruneMissing = false): void {
    const validIds = new Set(list.map((s) => s.id))
    const nextReports = { ...auditReports.value }
    const nextScripts = { ...roScripts.value }
    if (pruneMissing) {
      for (const k of Object.keys(nextReports)) {
        if (!validIds.has(k)) delete nextReports[k]
      }
      for (const k of Object.keys(nextScripts)) {
        if (!validIds.has(k)) delete nextScripts[k]
      }
    }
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
    const seq = ++fetchSeq
    loading.value = true
    error.value = null
    try {
      const list = (await api.listServers()) ?? []
      if (seq !== fetchSeq) return
      servers.value = list
      hydrateAuditCaches(list, true)
      void refreshNotes()
    } catch (err) {
      if (seq !== fetchSeq) return
      error.value = err instanceof Error ? err.message : String(err)
    } finally {
      if (seq === fetchSeq) {
        loading.value = false
      }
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
    bumpCatalogVersion()
    return saved
  }

  async function deleteServer(id: string): Promise<{ basketCleared: boolean }> {
    error.value = null
    setBusy(id, true)
    try {
      await api.deleteServer(id)
      servers.value = servers.value.filter((s) => s.id !== id)
      clearServerRuntimeCaches(id)
      const basket = useContextBasketStore()
      const hadBasketItems = basket.totalCount > 0
      if (hadBasketItems) {
        // shortcut: vacía toda la canasta; asociar cada entrada a su servidor si esto molesta
        basket.clearBasket()
      }
      bumpCatalogVersion()
      return { basketCleared: hadBasketItems }
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      busyServerIds.value = removeRecordKey(busyServerIds.value, id)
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

  async function grantAmberOverride(req: GrantAmberOverrideRequest): Promise<ServerView> {
    error.value = null
    setBusy(req.server_id, true)
    try {
      const updated = await api.grantAmberOverride(req)
      const exists = servers.value.some((s) => s.id === updated.id)
      servers.value = exists
        ? servers.value.map((s) => (s.id === updated.id ? updated : s))
        : [...servers.value, updated]
      hydrateAuditCaches([updated])
      return updated
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      busyServerIds.value = removeRecordKey(busyServerIds.value, req.server_id)
    }
  }

  async function revokeAmberOverride(serverID: string): Promise<ServerView> {
    error.value = null
    setBusy(serverID, true)
    try {
      const updated = await api.revokeAmberOverride(serverID)
      const exists = servers.value.some((s) => s.id === updated.id)
      servers.value = exists
        ? servers.value.map((s) => (s.id === updated.id ? updated : s))
        : [...servers.value, updated]
      hydrateAuditCaches([updated])
      return updated
    } catch (err) {
      error.value = err instanceof Error ? err.message : String(err)
      throw err
    } finally {
      busyServerIds.value = removeRecordKey(busyServerIds.value, serverID)
    }
  }

  async function startScan(id: string, ephemeralPassword = ''): Promise<string> {
    error.value = null
    try {
      const scanRunId = await api.startScan(id, ephemeralPassword)
      scanProgress.value = removeRecordKey(scanProgress.value, id)
      lastScanDone.value = removeRecordKey(lastScanDone.value, id)
      scanErrors.value = removeRecordKey(scanErrors.value, id)
      scanWarnings.value = { ...scanWarnings.value, [id]: [] }
      servers.value = servers.value.map((s) => (s.id === id ? { ...s, scanning: true } : s))
      return scanRunId
    } catch (err) {
      void fetchServers()
      throw err
    }
  }

  async function startScanWithOptions(req: StartScanRequest): Promise<string> {
    error.value = null
    const id = req.server_id
    try {
      const client = getApi()
      const scanRunId =
        typeof client.startScanWithOptions === 'function'
          ? await client.startScanWithOptions(req)
          : await client.startScan(id, req.ephemeral_password)
      scanProgress.value = removeRecordKey(scanProgress.value, id)
      lastScanDone.value = removeRecordKey(lastScanDone.value, id)
      scanErrors.value = removeRecordKey(scanErrors.value, id)
      scanWarnings.value = { ...scanWarnings.value, [id]: [] }
      servers.value = servers.value.map((s) => (s.id === id ? { ...s, scanning: true } : s))
      return scanRunId
    } catch (err) {
      void fetchServers()
      throw err
    }
  }

  async function pauseScan(id: string): Promise<void> {
    error.value = null
    await api.pauseScan(id)
  }

  async function resumeScan(id: string): Promise<void> {
    error.value = null
    await api.resumeScan(id)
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
    scanErrors,
    catalogVersion,
    serverNotes,
    databaseNotes,
    bumpCatalogVersion,
    resetForWorkspaceSwitch,
    refreshNotes,
    bindScanEvents,
    unbindScanEvents,
    fetchServers,
    saveServer,
    deleteServer,
    testAndAuditServer,
    fetchReadOnlyScript,
    grantAmberOverride,
    revokeAmberOverride,
    startScan,
    startScanWithOptions,
    pauseScan,
    resumeScan,
    cancelScan,
  }
})
