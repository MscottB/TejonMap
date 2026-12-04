import type {
  AIConfigView,
  AIProviderConfig,
  AppStatus,
  AuditReport,
  ExportBundleRequest,
  SaveServerRequest,
  ServerView,
  TejonApi,
  UnsubscribeFn,
} from './api'

export function createFallbackMockApi(): TejonApi {
  let appStatus: AppStatus = {
    disclaimer_accepted: true,
    disclaimer_accepted_at: '',
    passphrase_enabled: false,
    vault_unlocked: true,
    app_version: '1.0.0-dev',
    git_commit: 'dev',
    build_date: '',
    locale: 'es',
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
    async setLocale(locale: string) {
      const normalized = locale.toLowerCase().startsWith('en') ? 'en' : 'es'
      appStatus = { ...appStatus, locale: normalized }
      return normalized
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
    async lockVault() {
      if (!appStatus.passphrase_enabled) {
        throw new Error('Master passphrase is not enabled')
      }
      appStatus = { ...appStatus, vault_unlocked: false }
    },
    async changeMasterPassphrase(_cur: string, nextPass: string) {
      appStatus = { ...appStatus, passphrase_enabled: Boolean(nextPass), vault_unlocked: true }
    },
    async disableMasterPassphrase() {
      appStatus = { ...appStatus, passphrase_enabled: false, vault_unlocked: true }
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
    async testConnectionDraft(req: SaveServerRequest) {
      return {
        status: 'green',
        engine_version: req.engine === 'postgres' ? 'PostgreSQL 15.4' : 'Microsoft SQL Server 2019',
        engine_major_version: 15,
        engine_edition: req.engine === 'postgres' ? 'Community' : 'Standard Edition',
        issues: [],
        warnings: [],
        recommended_ro_script:
          req.engine === 'postgres'
            ? 'GRANT pg_read_all_stats TO tejon_ro;'
            : 'GRANT VIEW ANY DEFINITION TO [tejon_ro];',
      }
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
      return {
        ...aiConfig,
        timeout_seconds: aiConfig.timeout_seconds ?? 120,
        response_language: aiConfig.response_language ?? 'auto',
        saved_key_providers: aiConfig.has_api_key ? [aiConfig.provider_id || 'openai'] : [],
      }
    },
    async saveAIConfig(cfg: AIProviderConfig, apiKey: string) {
      aiConfig = {
        ...cfg,
        has_api_key: Boolean(apiKey.trim()) || aiConfig.has_api_key,
      }
    },
    async deleteAIAPIKey() {
      aiConfig = { ...aiConfig, has_api_key: false }
    },
    async testAIConnection(cfg: AIProviderConfig) {
      return {
        ok: true,
        latency_ms: 42,
        provider_id: cfg.provider_id,
        endpoint: cfg.base_url,
        model: cfg.model,
        model_verified: true,
        available_models: cfg.model ? [cfg.model] : [],
        message: 'Conexión verificada (mock)',
      }
    },
    async listAIModels(cfg: AIProviderConfig) {
      return cfg.model ? [cfg.model] : ['gpt-4o-mini']
    },
    async selectBundleFile() {
      return 'team.tejonmap'
    },
    async exportTeamBundle(_req: ExportBundleRequest) {
      return 'team.tejonmap'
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
          bookmarks_added: 0,
          saved_queries_added: 0,
        },
        package_summary: {
          servers: 0,
          databases: 0,
          objects: 0,
          routines: 0,
          annotations: 0,
          dependencies: 0,
          manual_links: 0,
          presets: 0,
          bookmarks: 0,
          saved_queries: 0,
        },
      }
    },
    async importTeamBundle(req) {
      return {
        preview: {
          status: 'ready_to_merge',
          bundle_id: 'mock-bundle',
          exported_at: new Date().toISOString(),
          exported_by: 'mock',
          content_sha256: req.expected_sha256 || 'mock-sha256',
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
        },
        switched_workspace: req.import_mode === 'separate_workspace',
      }
    },
    async listWorkspaces() {
      return [
        {
          id: 'default',
          name: 'Mi espacio local',
          is_default: true,
          is_active: true,
          server_count: servers.length,
          annotation_count: 0,
        },
      ]
    },
    async switchWorkspace(workspaceID) {
      return {
        id: workspaceID || 'default',
        name: workspaceID === 'default' ? 'Mi espacio local' : workspaceID,
        is_default: workspaceID === 'default',
        is_active: true,
        server_count: servers.length,
        annotation_count: 0,
      }
    },
    async renameWorkspace(workspaceID, newName) {
      return {
        id: workspaceID,
        name: newName,
        is_default: false,
        is_active: true,
        server_count: 0,
        annotation_count: 0,
      }
    },
    async deleteWorkspace() {},
    async getGraph(level) {
      return { level, nodes: [], edges: [] }
    },
    async bindManualLink(req) {
      return {
        id: req.id || `ml-${Date.now()}`,
        external_link_id: req.external_link_id,
        source_server_id: req.source_server_id,
        target_server_id: req.target_server_id,
        target_database_id: req.target_database_id,
        label: req.label,
        notes: req.notes,
      }
    },
    async deleteManualLink() {},
    async searchCatalog(query) {
      return { query, objects: [], columns: [], routines: [], annotations: [] }
    },
    async getObjectDetail(objectID) {
      throw new Error(`Object ${objectID} not found in mock mode`)
    },
    async getRoutineDetail(routineID) {
      throw new Error(`Routine ${routineID} not found in mock mode`)
    },
    async findReferencingRoutines() {
      return []
    },
    async listPrincipals() {
      return []
    },
    async listServerDatabases() {
      return []
    },
    async listDatabaseCatalog(databaseID) {
      return {
        database: {
          id: databaseID,
          server_id: '',
          name: databaseID,
          state: 'ONLINE',
          accessible: true,
          owner: '',
          collation: '',
          size_mb: 0,
          metadata_json: '',
          last_seen_at: '',
        },
        objects: [],
        routines: [],
      }
    },
    async queryPrincipalAccess(principalID) {
      throw new Error(`Principal ${principalID} not found in mock mode`)
    },
    async queryTargetAccess(serverID, dbName, objectName) {
      return { server_id: serverID, db_name: dbName, object_name: objectName, entries: [] }
    },
    async upsertAnnotation(req) {
      return {
        id: `ann-${Date.now()}`,
        target_kind: req.target_kind,
        target_key: req.target_key,
        notes: req.notes,
        source: req.source || 'human',
        revision: 1,
        updated_at: new Date().toISOString(),
      }
    },
    async listAnnotations() {
      return []
    },
    async deleteAnnotation() {},
    async importAnnotationDraftsJSON() {
      return []
    },
    async upsertCatalogDependency(req) {
      return {
        id: `dep-${Date.now()}`,
        source_kind: req.source_kind,
        source_key: req.source_key,
        target_kind: req.target_kind,
        target_key: req.target_key,
        notes: req.notes,
        source: 'human',
        updated_at: new Date().toISOString(),
      }
    },
    async listCatalogDependencies() {
      return []
    },
    async deleteCatalogDependency() {},
    async askAIAboutCatalog(req) {
      return {
        answer: `Respuesta simulada para: ${req.question}`,
        used: [],
        privacy_summary: {
          row_data_included: false,
          secrets_redacted: true,
          hosts_anonymized: req.redact_hosts,
        },
        target_host: 'mock',
        truncated: false,
      }
    },
    async expandOneHopFK(objectIDs) {
      return [...objectIDs]
    },
    async expandReferencingRoutines() {
      return []
    },
    async buildManualInferencePrompt(req) {
      return `Manual inference prompt (${req.object_ids.length} objects)`
    },
    async previewAIContext(req) {
      const content =
        req.format === 'mermaid'
          ? 'erDiagram\n'
          : req.format === 'json'
            ? '{"objects":[]}'
            : '# TejonMap AI Context\n'
      return {
        content,
        char_count: content.length,
        estimated_tokens: Math.ceil(content.length / 4),
        privacy_summary: {
          row_data_included: false,
          secrets_redacted: true,
          hosts_anonymized: req.redact_hosts,
        },
      }
    },
    async saveAIContextFile() {
      return 'tejonmap-context.md'
    },
    async listPresets() {
      return []
    },
    async savePreset(preset) {
      return {
        ...preset,
        id: preset.id || `preset-${Date.now()}`,
        created_at: preset.created_at || new Date().toISOString(),
        updated_at: new Date().toISOString(),
      }
    },
    async deletePreset() {},
    async inferDescriptionsWithAI() {
      return []
    },
    async listSavedQueries() {
      return []
    },
    async saveSavedQuery(rec) {
      return { ...rec, id: rec.id || `sq-${Date.now()}` }
    },
    async deleteSavedQuery() {},
    async executeReadOnlyQuery(req) {
      return {
        columns: ['id', 'resultado'],
        column_types: ['int', 'varchar(50)'],
        rows: [[1, 'ok']],
        row_count: 1,
        truncated: false,
        max_rows: req.max_rows || 500,
        duration_ms: 12,
        database: req.database_name || 'master',
      }
    },
    async cancelReadOnlyQuery() {},
    async exportSavedQueriesJSON() {
      return '{"version":"tejonmap-queries-v1","queries":[]}'
    },
    async importSavedQueriesJSON() {
      return []
    },
    async saveTextExportFile(defaultFilename) {
      return defaultFilename
    },
    async exportReadOnlyQueryToFile(req) {
      return {
        export_id: req.export_id || 'mock-export',
        file_path: req.default_filename || 'tejonmap-consulta.csv',
        format: req.format || 'csv',
        row_count: 0,
        duration_ms: 1,
        database: req.database_name || '',
        cancelled: false,
      }
    },
    async cancelQueryExport() {},
    async listCatalogBookmarks() {
      return []
    },
    async upsertCatalogBookmark(rec) {
      return { ...rec, id: rec.id || `bm-${Date.now()}` }
    },
    async deleteCatalogBookmark() {},
    async suggestSmartContext(req) {
      return {
        query: req.query,
        server_ids: [],
        database_ids: [],
        object_ids: [],
        routine_ids: [],
        saved_query_ids: [],
        labels: {},
        items: [],
        estimated_tokens: 0,
        token_budget: req.token_budget || 6000,
        omitted_count: 0,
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
