export type EngineKind = 'mssql' | 'postgres' | 'mysql' | 'mariadb' | 'oracle'
export type AuthMode = 'sql' | 'windows_sspi' | 'windows_ntlm' | 'pg_password'
export type TLSMode = 'disable' | 'true' | 'strict' | 'legacy_tls10'
export type AuditStatus = '' | 'green' | 'amber' | 'red'
export type ConflictPolicy = 'reject_downgrade' | 'keep_newer' | 'force_overwrite'
export type ExportFormat = 'markdown' | 'mermaid' | 'json'

export interface AppStatus {
  disclaimer_accepted: boolean
  disclaimer_accepted_at: string
  passphrase_enabled: boolean
  vault_unlocked: boolean
}

export interface ServerView {
  id: string
  name: string
  engine: EngineKind
  engine_version: string
  engine_major_version: number
  engine_edition: string
  host: string
  port: number
  instance_name: string
  default_db: string
  auth_mode: AuthMode
  username: string
  tls_mode: TLSMode
  trust_server_cert: boolean
  save_password: boolean
  has_saved_password: boolean
  ro_override_allowed: boolean
  last_audit_status: AuditStatus
  last_audit_json: string
  last_scanned_at: string
  database_count: number
  scanning: boolean
}

export interface SaveServerRequest {
  id: string
  name: string
  engine: EngineKind
  host: string
  port: number
  instance_name: string
  default_db: string
  auth_mode: AuthMode
  username: string
  password: string
  tls_mode: TLSMode
  trust_server_cert: boolean
  save_password: boolean
  ro_override_allowed: boolean
}

export interface AuditIssue {
  code: string
  severity: string
  message: string
  detail: string
}

export interface AuditReport {
  status: AuditStatus
  engine_version: string
  engine_major_version: number
  engine_edition: string
  issues: AuditIssue[]
  warnings: string[]
  recommended_ro_script: string
}

export interface ScanProgressEvent {
  scan_run_id: string
  server_id: string
  phase: string
  database?: string
  current: number
  total: number
  percent: number
  message: string
}

export interface ScanWarningEvent {
  scan_run_id: string
  server_id: string
  database?: string
  warning: string
}

export interface ScanDoneEvent {
  scan_run_id: string
  server_id: string
  status: string
  warnings?: string[]
  error_message?: string
  db_count: number
  object_count: number
  routine_count: number
}

export interface AIProviderConfig {
  enabled: boolean
  provider_id: string
  base_url: string
  model: string
}

export interface AIConfigView extends AIProviderConfig {
  has_api_key: boolean
}

export interface ExportBundleRequest {
  exported_by: string
  passphrase: string
  anonymize_hosts: boolean
}

export interface DiffSummary {
  servers_added: number
  servers_updated: number
  objects_added: number
  objects_updated: number
  routines_added: number
  routines_updated: number
  annotations_added: number
  annotations_updated: number
  manual_links_added: number
  presets_added: number
}

export interface ImportConflict {
  entity_kind: string
  target_key: string
  local_timestamp: string
  bundle_timestamp: string
  reason: string
}

export interface ImportPreview {
  status: 'no_changes' | 'downgrade_blocked' | 'ready_to_merge' | string
  bundle_id: string
  exported_at: string
  exported_by: string
  content_sha256: string
  diff_summary: DiffSummary
  conflicts?: ImportConflict[]
  blocked_reason?: string
}

export interface GraphFilter {
  engines: EngineKind[]
  provenances: string[]
  show_session_bridges: boolean
  show_unmapped_nodes: boolean
}

export interface GraphNode {
  id: string
  type: string
  label: string
  engine: string
  provenance: string
  data: Record<string, unknown>
}

export interface GraphEdge {
  id: string
  source: string
  target: string
  label: string
  provenance: string
  dashed: boolean
  data: Record<string, unknown>
}

export interface GraphPayload {
  level: number
  nodes: GraphNode[]
  edges: GraphEdge[]
}

export interface BindManualLinkRequest {
  id: string
  external_link_id: string
  source_server_id: string
  target_server_id: string
  target_database_id: string
  label: string
  notes: string
}

export interface ManualLinkRecord {
  id: string
  external_link_id: string
  source_server_id: string
  target_server_id: string
  target_database_id: string
  label: string
  notes: string
}

export interface DatabaseRecord {
  id: string
  server_id: string
  name: string
  state: string
  accessible: boolean
  owner: string
  collation: string
  size_mb: number
  metadata_json: string
  last_seen_at: string
}

export interface DBObjectRecord {
  id: string
  database_id: string
  schema_name: string
  name: string
  object_type: string
  parent_object_id: string
  row_estimate: number
  description: string
  is_encrypted: boolean
  metadata_json: string
  content_hash: string
  last_seen_at: string
}

export interface ColumnRecord {
  id: string
  object_id: string
  ordinal_pos: number
  name: string
  data_type: string
  is_nullable: boolean
  is_pk: boolean
  default_expr: string
  description: string
  check_or_enum_values: string
}

export interface ForeignKeyRecord {
  id: string
  database_id: string
  constraint_name: string
  src_object_id: string
  src_column: string
  dst_object_id: string
  dst_column: string
}

export interface RoutineRecord {
  id: string
  database_id: string
  schema_name: string
  name: string
  routine_type: string
  signature: string
  description: string
  definition: string
  is_encrypted: boolean
  content_hash: string
  last_seen_at: string
}

export interface PrincipalRecord {
  id: string
  server_id: string
  database_id: string
  name: string
  principal_type: string
  is_superuser_or_sysadmin: boolean
  is_disabled: boolean
  metadata_json: string
}

export interface PermissionRecord {
  id: string
  server_id: string
  database_id: string
  principal_id: string
  scope_type: string
  object_name: string
  permission_name: string
  state: string
}

export interface AnnotationRecord {
  id: string
  target_kind: string
  target_key: string
  notes: string
  source: string
  revision: number
  updated_at: string
}

export interface SearchObjectHit extends DBObjectRecord {
  server_id: string
  server_name: string
  database_name: string
}

export interface SearchColumnHit extends ColumnRecord {
  database_id: string
  database_name: string
  schema_name: string
  object_name: string
}

export interface SearchRoutineHit {
  id: string
  database_id: string
  server_id: string
  server_name: string
  database_name: string
  schema_name: string
  name: string
  routine_type: string
  signature: string
  description: string
  match_snippet?: string
}

export interface SearchResults {
  query: string
  objects: SearchObjectHit[]
  columns: SearchColumnHit[]
  routines: SearchRoutineHit[]
  annotations: AnnotationRecord[]
}

export interface ObjectDetail {
  object: DBObjectRecord
  database: DatabaseRecord
  server: ServerView
  columns: ColumnRecord[]
  foreign_keys: ForeignKeyRecord[]
  annotations: AnnotationRecord[]
}

export interface RoutineHit {
  routine_id: string
  schema_name: string
  routine_name: string
  routine_type: string
  access_kind: 'WRITE' | 'READ' | string
  has_conditional_logic: boolean
  snippets: string[]
}

export interface PrincipalAccessView {
  principal: PrincipalRecord
  inherited_roles: PrincipalRecord[]
  permissions: PermissionRecord[]
}

export interface TargetAccessEntry {
  principal: PrincipalRecord
  permission: PermissionRecord
  via_role?: string
}

export interface TargetAccessView {
  server_id: string
  db_name: string
  object_name: string
  entries: TargetAccessEntry[]
}

export interface UpsertAnnotationRequest {
  target_kind: string
  target_key: string
  notes: string
  source: string
}

export interface ExportRequest {
  server_ids: string[]
  database_ids: string[]
  object_ids: string[]
  routine_ids: string[]
  link_ids: string[]
  include_permissions: boolean
  format: ExportFormat
  redact_hosts: boolean
}

export interface PrivacySummary {
  row_data_included: boolean
  secrets_redacted: boolean
  hosts_anonymized: boolean
}

export interface ExportResult {
  content: string
  char_count: number
  estimated_tokens: number
  privacy_summary: PrivacySummary
}

export interface ContextPresetRecord {
  id: string
  name: string
  description: string
  selection_json: string
  format: string
  redact_hosts: boolean
  created_at: string
  updated_at: string
}

export type UnsubscribeFn = () => void

export interface TejonApi {
  getAppStatus(): Promise<AppStatus>
  acceptDisclaimer(): Promise<void>
  unlockVault(pass: string): Promise<void>
  setMasterPassphrase(pass: string): Promise<void>

  listServers(): Promise<ServerView[]>
  saveServer(req: SaveServerRequest): Promise<ServerView>
  deleteServer(id: string): Promise<void>
  testAndAuditServer(id: string, ephemeralPassword: string): Promise<AuditReport>
  getReadOnlyScript(id: string): Promise<string>
  startScan(id: string, ephemeralPassword: string): Promise<string>
  cancelScan(id: string): Promise<void>

  getAIConfig(): Promise<AIConfigView>
  saveAIConfig(cfg: AIProviderConfig, apiKey: string): Promise<void>

  exportTeamBundle(req: ExportBundleRequest, targetPath: string): Promise<string>
  previewTeamBundle(filePath: string, passphrase: string): Promise<ImportPreview>
  importTeamBundle(filePath: string, passphrase: string, policy: ConflictPolicy): Promise<ImportPreview>

  getGraph?(level: number, focusID: string, objectIDs: string[], filter: GraphFilter): Promise<GraphPayload>
  bindManualLink?(req: BindManualLinkRequest): Promise<ManualLinkRecord>
  deleteManualLink?(id: string): Promise<void>
  searchCatalog?(query: string): Promise<SearchResults>
  getObjectDetail?(objectID: string): Promise<ObjectDetail>
  getRoutineDetail?(routineID: string): Promise<RoutineRecord>
  findReferencingRoutines?(databaseID: string, tableName: string, columnName: string): Promise<RoutineHit[]>
  queryPrincipalAccess?(principalID: string): Promise<PrincipalAccessView>
  queryTargetAccess?(serverID: string, dbName: string, objectName: string): Promise<TargetAccessView>
  upsertAnnotation?(req: UpsertAnnotationRequest): Promise<AnnotationRecord>
  listAnnotations?(targetKind: string, targetKeyPrefix: string): Promise<AnnotationRecord[]>
  importAnnotationDraftsJSON?(rawJSON: string): Promise<AnnotationRecord[]>
  expandOneHopFK?(objectIDs: string[]): Promise<string[]>
  expandReferencingRoutines?(objectIDs: string[]): Promise<string[]>
  buildManualInferencePrompt?(req: ExportRequest): Promise<string>
  previewAIContext?(req: ExportRequest): Promise<ExportResult>
  saveAIContextFile?(req: ExportRequest, targetPath: string): Promise<string>
  listPresets?(): Promise<ContextPresetRecord[]>
  savePreset?(preset: ContextPresetRecord): Promise<ContextPresetRecord>
  deletePreset?(id: string): Promise<void>
  inferDescriptionsWithAI?(req: ExportRequest): Promise<AnnotationRecord[]>

  eventsOn<T = unknown>(eventName: string, callback: (data: T) => void): UnsubscribeFn
}

interface WailsServiceProxy {
  GetAppStatus(): Promise<AppStatus>
  AcceptDisclaimer(): Promise<void>
  UnlockVault(pass: string): Promise<void>
  SetMasterPassphrase(pass: string): Promise<void>
  ListServers(): Promise<ServerView[]>
  SaveServer(req: SaveServerRequest): Promise<ServerView>
  DeleteServer(id: string): Promise<void>
  TestAndAuditServer(id: string, ephemeralPassword: string): Promise<AuditReport>
  GetReadOnlyScript(id: string): Promise<string>
  StartScan(id: string, ephemeralPassword: string): Promise<string>
  CancelScan(id: string): Promise<void>
  GetGraph(level: number, focusID: string, objectIDs: string[], filter: GraphFilter): Promise<GraphPayload>
  BindManualLink(req: BindManualLinkRequest): Promise<ManualLinkRecord>
  DeleteManualLink(id: string): Promise<void>
  SearchCatalog(query: string): Promise<SearchResults>
  GetObjectDetail(objectID: string): Promise<ObjectDetail>
  GetRoutineDetail(routineID: string): Promise<RoutineRecord>
  FindReferencingRoutines(databaseID: string, tableName: string, columnName: string): Promise<RoutineHit[]>
  QueryPrincipalAccess(principalID: string): Promise<PrincipalAccessView>
  QueryTargetAccess(serverID: string, dbName: string, objectName: string): Promise<TargetAccessView>
  UpsertAnnotation(req: UpsertAnnotationRequest): Promise<AnnotationRecord>
  ListAnnotations(targetKind: string, targetKeyPrefix: string): Promise<AnnotationRecord[]>
  ImportAnnotationDraftsJSON(rawJSON: string): Promise<AnnotationRecord[]>
  ExpandOneHopFK(objectIDs: string[]): Promise<string[]>
  ExpandReferencingRoutines(objectIDs: string[]): Promise<string[]>
  BuildManualInferencePrompt(req: ExportRequest): Promise<string>
  PreviewAIContext(req: ExportRequest): Promise<ExportResult>
  SaveAIContextFile(req: ExportRequest, targetPath: string): Promise<string>
  ListPresets(): Promise<ContextPresetRecord[]>
  SavePreset(preset: ContextPresetRecord): Promise<ContextPresetRecord>
  DeletePreset(id: string): Promise<void>
  GetAIConfig(): Promise<AIConfigView>
  SaveAIConfig(cfg: AIProviderConfig, apiKey: string): Promise<void>
  InferDescriptionsWithAI(req: ExportRequest): Promise<AnnotationRecord[]>
  ExportTeamBundle(req: ExportBundleRequest, targetPath: string): Promise<string>
  PreviewTeamBundle(filePath: string, passphrase: string): Promise<ImportPreview>
  ImportTeamBundle(filePath: string, passphrase: string, policy: ConflictPolicy): Promise<ImportPreview>
}

interface WailsWindow extends Window {
  go?: {
    app?: {
      Service?: WailsServiceProxy
    }
  }
  runtime?: {
    EventsOn?: (eventName: string, callback: (...data: unknown[]) => void) => UnsubscribeFn
  }
}

function getWailsService(): WailsServiceProxy | undefined {
  if (typeof window === 'undefined') return undefined
  return (window as WailsWindow).go?.app?.Service
}

function createFallbackMockApi(): TejonApi {
  let appStatus: AppStatus = {
    disclaimer_accepted: true,
    disclaimer_accepted_at: '',
    passphrase_enabled: false,
    vault_unlocked: true,
  }
  let servers: ServerView[] = []
  let aiConfig: AIConfigView = {
    enabled: false,
    provider_id: 'default',
    base_url: 'https://api.openai.com/v1',
    model: 'gpt-4o-mini',
    has_api_key: false,
  }
  const listeners = new Map<string, Set<(data: unknown) => void>>()

  return {
    async getAppStatus() {
      return { ...appStatus }
    },
    async acceptDisclaimer() {
      appStatus = {
        ...appStatus,
        disclaimer_accepted: true,
        disclaimer_accepted_at: new Date().toISOString(),
      }
    },
    async unlockVault() {
      appStatus = { ...appStatus, vault_unlocked: true }
    },
    async setMasterPassphrase(pass: string) {
      appStatus = { ...appStatus, passphrase_enabled: Boolean(pass), vault_unlocked: true }
    },
    async listServers() {
      return servers.map((s) => ({ ...s }))
    },
    async saveServer(req: SaveServerRequest) {
      const id = req.id || `srv-${Date.now()}`
      const existing = servers.find((s) => s.id === id)
      const saved: ServerView = {
        id,
        name: req.name,
        engine: req.engine,
        engine_version: existing?.engine_version ?? '',
        engine_major_version: existing?.engine_major_version ?? 0,
        engine_edition: existing?.engine_edition ?? '',
        host: req.host,
        port: req.port,
        instance_name: req.instance_name,
        default_db: req.default_db,
        auth_mode: req.auth_mode,
        username: req.username,
        tls_mode: req.tls_mode,
        trust_server_cert: req.trust_server_cert,
        save_password: req.save_password,
        has_saved_password: req.save_password ? Boolean(req.password || existing?.has_saved_password) : false,
        ro_override_allowed: req.ro_override_allowed,
        last_audit_status: existing?.last_audit_status ?? '',
        last_audit_json: existing?.last_audit_json ?? '',
        last_scanned_at: existing?.last_scanned_at ?? '',
        database_count: existing?.database_count ?? 0,
        scanning: existing?.scanning ?? false,
      }
      servers = existing ? servers.map((s) => (s.id === id ? saved : s)) : [...servers, saved]
      return { ...saved }
    },
    async deleteServer(id: string) {
      servers = servers.filter((s) => s.id !== id)
    },
    async testAndAuditServer(id: string) {
      const srv = servers.find((s) => s.id === id)
      const report: AuditReport = {
        status: 'green',
        engine_version: srv?.engine === 'postgres' ? 'PostgreSQL 15.4' : 'Microsoft SQL Server 2019',
        engine_major_version: 15,
        engine_edition: srv?.engine === 'postgres' ? 'Community' : 'Standard Edition',
        issues: [],
        warnings: [],
        recommended_ro_script:
          srv?.engine === 'postgres'
            ? 'GRANT pg_read_all_stats TO tejon_ro;'
            : 'GRANT VIEW ANY DEFINITION TO [tejon_ro];',
      }
      servers = servers.map((s) =>
        s.id === id
          ? {
              ...s,
              engine_version: report.engine_version,
              engine_major_version: report.engine_major_version,
              engine_edition: report.engine_edition,
              last_audit_status: report.status,
              last_audit_json: JSON.stringify(report),
            }
          : s
      )
      return report
    },
    async getReadOnlyScript(id: string) {
      const srv = servers.find((s) => s.id === id)
      return srv?.engine === 'postgres'
        ? 'GRANT pg_read_all_stats TO tejon_ro;'
        : 'GRANT VIEW ANY DEFINITION TO [tejon_ro];'
    },
    async startScan(id: string) {
      servers = servers.map((s) => (s.id === id ? { ...s, scanning: true } : s))
      return `scan-${id}`
    },
    async cancelScan(id: string) {
      servers = servers.map((s) => (s.id === id ? { ...s, scanning: false } : s))
    },
    async getAIConfig() {
      return { ...aiConfig }
    },
    async saveAIConfig(cfg: AIProviderConfig, apiKey: string) {
      aiConfig = {
        ...cfg,
        has_api_key: Boolean(apiKey.trim()) || aiConfig.has_api_key,
      }
    },
    async exportTeamBundle(_req: ExportBundleRequest, targetPath: string) {
      return targetPath || 'team.tejonbundle.json'
    },
    async previewTeamBundle() {
      return {
        status: 'ready_to_merge',
        bundle_id: 'mock-bundle',
        exported_at: new Date().toISOString(),
        exported_by: 'mock',
        content_sha256: 'mock-sha256',
        diff_summary: {
          servers_added: 0,
          servers_updated: 0,
          objects_added: 0,
          objects_updated: 0,
          routines_added: 0,
          routines_updated: 0,
          annotations_added: 0,
          annotations_updated: 0,
          manual_links_added: 0,
          presets_added: 0,
        },
      }
    },
    async importTeamBundle() {
      return {
        status: 'ready_to_merge',
        bundle_id: 'mock-bundle',
        exported_at: new Date().toISOString(),
        exported_by: 'mock',
        content_sha256: 'mock-sha256',
        diff_summary: {
          servers_added: 0,
          servers_updated: 0,
          objects_added: 0,
          objects_updated: 0,
          routines_added: 0,
          routines_updated: 0,
          annotations_added: 0,
          annotations_updated: 0,
          manual_links_added: 0,
          presets_added: 0,
        },
      }
    },
    eventsOn<T = unknown>(eventName: string, callback: (data: T) => void): UnsubscribeFn {
      let set = listeners.get(eventName)
      if (!set) {
        set = new Set()
        listeners.set(eventName, set)
      }
      const wrapped = callback as (data: unknown) => void
      set.add(wrapped)
      return () => {
        set?.delete(wrapped)
      }
    },
  }
}

const fallbackApi = createFallbackMockApi()
let apiOverride: TejonApi | null = null

export function setApiOverride(customApi: TejonApi): void {
  apiOverride = customApi
}

export function resetApiOverride(): void {
  apiOverride = null
}

function wailsApi(): TejonApi | null {
  const svc = getWailsService()
  if (!svc) return null
  return {
    getAppStatus: () => svc.GetAppStatus(),
    acceptDisclaimer: () => svc.AcceptDisclaimer(),
    unlockVault: (pass) => svc.UnlockVault(pass),
    setMasterPassphrase: (pass) => svc.SetMasterPassphrase(pass),
    listServers: () => svc.ListServers(),
    saveServer: (req) => svc.SaveServer(req),
    deleteServer: (id) => svc.DeleteServer(id),
    testAndAuditServer: (id, ephemeralPassword) => svc.TestAndAuditServer(id, ephemeralPassword),
    getReadOnlyScript: (id) => svc.GetReadOnlyScript(id),
    startScan: (id, ephemeralPassword) => svc.StartScan(id, ephemeralPassword),
    cancelScan: (id) => svc.CancelScan(id),
    getAIConfig: () => svc.GetAIConfig(),
    saveAIConfig: (cfg, apiKey) => svc.SaveAIConfig(cfg, apiKey),
    exportTeamBundle: (req, targetPath) => svc.ExportTeamBundle(req, targetPath),
    previewTeamBundle: (filePath, passphrase) => svc.PreviewTeamBundle(filePath, passphrase),
    importTeamBundle: (filePath, passphrase, policy) => svc.ImportTeamBundle(filePath, passphrase, policy),
    getGraph: (level, focusID, objectIDs, filter) => svc.GetGraph(level, focusID, objectIDs, filter),
    bindManualLink: (req) => svc.BindManualLink(req),
    deleteManualLink: (id) => svc.DeleteManualLink(id),
    searchCatalog: (query) => svc.SearchCatalog(query),
    getObjectDetail: (objectID) => svc.GetObjectDetail(objectID),
    getRoutineDetail: (routineID) => svc.GetRoutineDetail(routineID),
    findReferencingRoutines: (databaseID, tableName, columnName) =>
      svc.FindReferencingRoutines(databaseID, tableName, columnName),
    queryPrincipalAccess: (principalID) => svc.QueryPrincipalAccess(principalID),
    queryTargetAccess: (serverID, dbName, objectName) => svc.QueryTargetAccess(serverID, dbName, objectName),
    upsertAnnotation: (req) => svc.UpsertAnnotation(req),
    listAnnotations: (targetKind, targetKeyPrefix) => svc.ListAnnotations(targetKind, targetKeyPrefix),
    importAnnotationDraftsJSON: (rawJSON) => svc.ImportAnnotationDraftsJSON(rawJSON),
    expandOneHopFK: (objectIDs) => svc.ExpandOneHopFK(objectIDs),
    expandReferencingRoutines: (objectIDs) => svc.ExpandReferencingRoutines(objectIDs),
    buildManualInferencePrompt: (req) => svc.BuildManualInferencePrompt(req),
    previewAIContext: (req) => svc.PreviewAIContext(req),
    saveAIContextFile: (req, targetPath) => svc.SaveAIContextFile(req, targetPath),
    listPresets: () => svc.ListPresets(),
    savePreset: (preset) => svc.SavePreset(preset),
    deletePreset: (id) => svc.DeletePreset(id),
    inferDescriptionsWithAI: (req) => svc.InferDescriptionsWithAI(req),
    eventsOn<T = unknown>(eventName: string, callback: (data: T) => void): UnsubscribeFn {
      const rt = (window as WailsWindow).runtime
      if (rt?.EventsOn) {
        return rt.EventsOn(eventName, (payload: unknown) => {
          callback(payload as T)
        })
      }
      return fallbackApi.eventsOn(eventName, callback)
    },
  }
}

export function getApi(): TejonApi {
  if (apiOverride) return apiOverride
  return wailsApi() ?? fallbackApi
}

export const api: TejonApi = {
  getAppStatus: () => getApi().getAppStatus(),
  acceptDisclaimer: () => getApi().acceptDisclaimer(),
  unlockVault: (pass) => getApi().unlockVault(pass),
  setMasterPassphrase: (pass) => getApi().setMasterPassphrase(pass),
  listServers: () => getApi().listServers(),
  saveServer: (req) => getApi().saveServer(req),
  deleteServer: (id) => getApi().deleteServer(id),
  testAndAuditServer: (id, ephemeralPassword) => getApi().testAndAuditServer(id, ephemeralPassword),
  getReadOnlyScript: (id) => getApi().getReadOnlyScript(id),
  startScan: (id, ephemeralPassword) => getApi().startScan(id, ephemeralPassword),
  cancelScan: (id) => getApi().cancelScan(id),
  getAIConfig: () => getApi().getAIConfig(),
  saveAIConfig: (cfg, apiKey) => getApi().saveAIConfig(cfg, apiKey),
  exportTeamBundle: (req, targetPath) => getApi().exportTeamBundle(req, targetPath),
  previewTeamBundle: (filePath, passphrase) => getApi().previewTeamBundle(filePath, passphrase),
  importTeamBundle: (filePath, passphrase, policy) => getApi().importTeamBundle(filePath, passphrase, policy),
  eventsOn: (eventName, callback) => getApi().eventsOn(eventName, callback),
}
