import type {
  AIConfigView,
  AIProviderConfig,
  AnnotationRecord,
  ApplicationAssetRecord,
  ApplicationAssetSuggestion,
  ApplicationCoverageReport,
  ApplicationDetailView,
  ApplicationFilter,
  ApplicationRecord,
  AppStatus,
  AuditReport,
  BaselineDetail,
  BaselineFilter,
  BaselineRecord,
  CascadeRequest,
  CascadeResult,
  CatalogBookmarkRecord,
  CatalogDependencyRecord,
  CompareBaselinesRequest,
  CreateBaselineRequest,
  DatabaseRecord,
  DiffReport,
  ExportBundleRequest,
  FormatDiffReportRequest,
  GrantAmberOverrideRequest,
  MatchDatabasesRequest,
  MatchDatabasesResult,
  SaveApplicationAssetsRequest,
  SaveApplicationRequest,
  SaveServerRequest,
  SavedQueryRecord,
  SecurityAuditFilter,
  SecurityAuditRecord,
  ServerView,
  TejonApi,
  UnsubscribeFn,
  UpdateBaselineMetaRequest,
} from './api'
import { buildMockLogbookOverview, searchMockLogbook } from './mockLogbook'

export function createFallbackMockApi(): TejonApi {
  let appStatus: AppStatus = {
    disclaimer_accepted: true,
    disclaimer_accepted_at: '',
    eula_version: '2026-12-inkun-v1',
    passphrase_enabled: false,
    vault_unlocked: true,
    app_version: '1.0.0-dev',
    git_commit: 'dev',
    build_date: '',
    locale: 'es',
    enterprise_policy: {
      active: false,
      source: 'none',
      organization_name: '',
      block_amber_override: false,
      disable_adhoc_queries: false,
      require_ticket_for_amber: false,
      require_tls_strict: false,
      disable_remote_ai: false,
      enforce_host_redaction: false,
      disable_update_checks: false,
      warning: '',
    },
  }
  let servers: ServerView[] = []
  let databases: DatabaseRecord[] = []
  let annotations: AnnotationRecord[] = []
  let dependencies: CatalogDependencyRecord[] = []
  let bookmarks: CatalogBookmarkRecord[] = []
  let savedQueries: SavedQueryRecord[] = []
  let baselines: BaselineDetail[] = []
  let auditEntries: SecurityAuditRecord[] = []
  let nextAuditSeq = 1
  let aiConfig: AIConfigView = {
    enabled: false,
    provider_id: 'default',
    base_url: 'https://api.openai.com/v1',
    model: 'gpt-4o-mini',
    has_api_key: false,
  }
  const listeners = new Map<string, Set<(data: unknown) => void>>()
  let autoCheckUpdates = true
  const snapshotLogbookState = () => ({ servers, databases, annotations, dependencies, bookmarks, savedQueries })

  return {
    async getAppStatus() {
      return { ...appStatus }
    },
    async setLocale(locale: string) {
      const normalized = locale.toLowerCase().startsWith('en') ? 'en' : 'es'
      appStatus = { ...appStatus, locale: normalized }
      return normalized
    },
    async setUnsavedChanges() {
      // No-op in browser mock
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
        ro_override_allowed: existing?.ro_override_allowed ?? false,
        ro_override_mode: existing?.ro_override_mode ?? '',
        ro_override_expires_at: existing?.ro_override_expires_at ?? '',
        ro_override_reason: existing?.ro_override_reason ?? '',
        ro_override_ticket: existing?.ro_override_ticket ?? '',
        ro_override_actor: existing?.ro_override_actor ?? '',
        ro_override_accepted_at: existing?.ro_override_accepted_at ?? '',
        ro_override_audit_codes: existing?.ro_override_audit_codes ?? [],
        ro_override_expired: existing?.ro_override_expired ?? false,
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
      databases = databases.filter((d) => d.server_id !== id)
    },
    async deleteDatabase(databaseId: string) {
      databases = databases.filter((d) => d.id !== databaseId)
    },
    async testConnectionDraft(req: SaveServerRequest) {
      const isPg = req.engine === 'postgres'
      const isMysql = req.engine === 'mysql'
      const isMaria = req.engine === 'mariadb'
      return {
        status: 'green',
        engine_version: isPg
          ? 'PostgreSQL 15.4'
          : isMysql
            ? '8.0.36'
            : isMaria
              ? '11.4.2-MariaDB'
              : 'Microsoft SQL Server 2019',
        engine_major_version: isPg ? 15 : isMysql ? 8 : isMaria ? 11 : 15,
        engine_edition: isPg
          ? 'Community'
          : isMysql
            ? 'MySQL Community Server'
            : isMaria
              ? 'MariaDB Server'
              : 'Standard Edition',
        issues: [],
        warnings: [],
        recommended_ro_script: isPg
          ? 'GRANT pg_read_all_stats TO tejon_ro;'
          : isMysql || isMaria
            ? "GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';"
            : 'GRANT VIEW ANY DEFINITION TO [tejon_ro];',
      }
    },
    async testAndAuditServer(id: string) {
      const srv = servers.find((s) => s.id === id)
      const isPg = srv?.engine === 'postgres'
      const isMysql = srv?.engine === 'mysql'
      const isMaria = srv?.engine === 'mariadb'
      const report: AuditReport = {
        status: 'green',
        engine_version: isPg
          ? 'PostgreSQL 15.4'
          : isMysql
            ? '8.0.36'
            : isMaria
              ? '11.4.2-MariaDB'
              : 'Microsoft SQL Server 2019',
        engine_major_version: isPg ? 15 : isMysql ? 8 : isMaria ? 11 : 15,
        engine_edition: isPg
          ? 'Community'
          : isMysql
            ? 'MySQL Community Server'
            : isMaria
              ? 'MariaDB Server'
              : 'Standard Edition',
        issues: [],
        warnings: [],
        recommended_ro_script: isPg
          ? 'GRANT pg_read_all_stats TO tejon_ro;'
          : isMysql || isMaria
            ? "GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';"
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
      if (srv?.engine === 'postgres') return 'GRANT pg_read_all_stats TO tejon_ro;'
      if (srv?.engine === 'mysql' || srv?.engine === 'mariadb') {
        return "GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';"
      }
      return 'GRANT VIEW ANY DEFINITION TO [tejon_ro];'
    },
    async grantAmberOverride(req: GrantAmberOverrideRequest) {
      const srv = servers.find((s) => s.id === req.server_id)
      if (!srv) throw new Error(`Server ${req.server_id} not found`)
      if (appStatus.enterprise_policy?.block_amber_override) {
        throw new Error('Blocked by IT enterprise policy')
      }
      if (!req.responsibility_accepted) {
        throw new Error('Responsibility acceptance is required')
      }
      if (req.confirm_server_name.trim() !== srv.name.trim()) {
        throw new Error('Server confirmation name mismatch')
      }
      if (req.reason.trim().length < 8) {
        throw new Error('Reason must be at least 8 characters')
      }
      if (appStatus.enterprise_policy?.require_ticket_for_amber && !req.ticket_id.trim()) {
        throw new Error('Ticket is required by enterprise policy')
      }
      const now = new Date()
      const ttlMs = req.duration_mode === '7d' ? 7 * 86400_000 : 86400_000
      const updated: ServerView = {
        ...srv,
        ro_override_allowed: true,
        ro_override_mode: req.duration_mode,
        ro_override_expires_at: new Date(now.getTime() + ttlMs).toISOString(),
        ro_override_reason: req.reason.trim(),
        ro_override_ticket: req.ticket_id.trim(),
        ro_override_actor: 'mock-operator',
        ro_override_accepted_at: now.toISOString(),
        ro_override_audit_codes: srv.ro_override_audit_codes ?? [],
        ro_override_expired: false,
      }
      servers = servers.map((s) => (s.id === updated.id ? updated : s))
      auditEntries = [
        {
          seq: nextAuditSeq++,
          id: `audit-${Date.now()}`,
          occurred_at: now.toISOString(),
          event_type: 'amber_override_granted',
          severity: 'warning',
          workspace_id: 'default',
          actor_os: 'mock-operator',
          server_id: updated.id,
          server_name: updated.name,
          database_name: updated.default_db,
          summary: `Granted AMBER catalog-only override (${req.duration_mode}) for ${updated.name}`,
          details_json: JSON.stringify({ mode: req.duration_mode, ticket_id: req.ticket_id.trim() }),
          prev_hash: '0'.repeat(64),
          entry_hash: 'a'.repeat(64),
        },
        ...auditEntries,
      ]
      return { ...updated }
    },
    async revokeAmberOverride(serverID: string) {
      const srv = servers.find((s) => s.id === serverID)
      if (!srv) throw new Error(`Server ${serverID} not found`)
      const updated: ServerView = {
        ...srv,
        ro_override_allowed: false,
        ro_override_mode: '',
        ro_override_expires_at: '',
        ro_override_reason: '',
        ro_override_ticket: '',
        ro_override_actor: '',
        ro_override_accepted_at: '',
        ro_override_audit_codes: [],
        ro_override_expired: false,
      }
      servers = servers.map((s) => (s.id === updated.id ? updated : s))
      auditEntries = [
        {
          seq: nextAuditSeq++,
          id: `audit-${Date.now()}`,
          occurred_at: new Date().toISOString(),
          event_type: 'amber_override_revoked_manual',
          severity: 'info',
          workspace_id: 'default',
          actor_os: 'mock-operator',
          server_id: updated.id,
          server_name: updated.name,
          database_name: updated.default_db,
          summary: `Manually revoked AMBER override for ${updated.name}`,
          details_json: '{}',
          prev_hash: '0'.repeat(64),
          entry_hash: 'b'.repeat(64),
        },
        ...auditEntries,
      ]
      return { ...updated }
    },
    async listSecurityAuditLog(filter: SecurityAuditFilter) {
      const needle = (filter.search ?? '').trim().toLowerCase()
      const filtered = auditEntries.filter((e) => {
        if (filter.server_id && e.server_id !== filter.server_id) return false
        if (filter.event_type && e.event_type !== filter.event_type) return false
        if (filter.severity && e.severity.toLowerCase() !== filter.severity.toLowerCase()) return false
        if (
          needle &&
          ![e.event_type, e.summary, e.server_name, e.actor_os, e.details_json].some((v) =>
            v.toLowerCase().includes(needle)
          )
        ) {
          return false
        }
        return true
      })
      const offset = Math.max(0, filter.offset ?? 0)
      const limit = Math.min(200, Math.max(1, filter.limit ?? 50))
      return {
        entries: filtered.slice(offset, offset + limit),
        total: filtered.length,
      }
    },
    async verifySecurityAuditLog() {
      return {
        valid: true,
        total_entries: auditEntries.length,
        first_broken_seq: 0,
        detail: `verified ${auditEntries.length} entries`,
      }
    },
    async exportSecurityAuditLog(format: string) {
      return `tejonmap-security-audit.${format === 'json' ? 'json' : 'csv'}`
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
      return { query, match_mode: 'contains', objects: [], columns: [], routines: [], annotations: [] }
    },
    async searchCatalogWithOptions(req) {
      return {
        query: req.query,
        match_mode: req.match_mode === 'exact' ? 'exact' : 'contains',
        objects: [],
        columns: [],
        routines: [],
        annotations: [],
      }
    },
    async traceColumnUsage(objectID, columnName) {
      return {
        server_id: '',
        server_name: '',
        database_id: '',
        database_name: '',
        object_id: objectID,
        schema_name: 'dbo',
        object_name: objectID,
        column: {
          id: `col-${columnName}`,
          object_id: objectID,
          ordinal_pos: 1,
          name: columnName,
          data_type: 'int',
          is_nullable: false,
          is_pk: false,
          default_expr: '',
          description: '',
          check_or_enum_values: '',
        },
        annotations: [],
        outgoing_fks: [],
        incoming_fks: [],
        lookup_candidates: [],
        shared_columns: [],
        total_shared_columns: 0,
        routine_hits: [],
        total_routine_hits: 0,
      }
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
    async listServerDatabases(serverID: string) {
      return databases.filter((d) => d.server_id === serverID).map((d) => ({ ...d }))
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
      const saved: AnnotationRecord = {
        id: `ann-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
        target_kind: req.target_kind,
        target_key: req.target_key,
        notes: req.notes,
        source: req.source || 'human',
        revision: 1,
        updated_at: new Date().toISOString(),
      }
      if (saved.source === 'ai_draft') {
        annotations = [saved, ...annotations]
      } else {
        annotations = [
          saved,
          ...annotations.filter(
            (a) =>
              !(
                a.target_kind.toLowerCase() === saved.target_kind.toLowerCase() &&
                a.target_key.toLowerCase() === saved.target_key.toLowerCase() &&
                a.source !== 'ai_draft'
              )
          ),
        ]
      }
      return { ...saved }
    },
    async listAnnotations(targetKind: string, targetKeyPrefix: string) {
      const k = targetKind.trim().toLowerCase()
      const p = targetKeyPrefix.trim().toLowerCase()
      return annotations
        .filter((a) => (!k || a.target_kind.toLowerCase() === k) && (!p || a.target_key.toLowerCase().startsWith(p)))
        .map((a) => ({ ...a }))
    },
    async deleteAnnotation(id: string) {
      annotations = annotations.filter((a) => a.id !== id)
    },
    async importAnnotationDraftsJSON(rawJSON: string) {
      const parsed = JSON.parse(rawJSON) as unknown
      if (!Array.isArray(parsed)) return []
      const added: AnnotationRecord[] = parsed
        .filter((item): item is Partial<AnnotationRecord> => Boolean(item && typeof item === 'object'))
        .map((item, idx) => ({
          id: item.id || `draft-${Date.now()}-${idx}`,
          target_kind: String(item.target_kind ?? ''),
          target_key: String(item.target_key ?? ''),
          notes: String(item.notes ?? ''),
          source: 'ai_draft',
          revision: Number(item.revision ?? 1),
          updated_at: item.updated_at || new Date().toISOString(),
        }))
      annotations = [...added, ...annotations]
      return added.map((a) => ({ ...a }))
    },
    async upsertCatalogDependency(req) {
      const saved: CatalogDependencyRecord = {
        id: `dep-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
        source_kind: req.source_kind,
        source_key: req.source_key,
        target_kind: req.target_kind,
        target_key: req.target_key,
        notes: req.notes,
        source: 'human',
        updated_at: new Date().toISOString(),
      }
      dependencies = [
        saved,
        ...dependencies.filter(
          (d) =>
            !(
              d.source_kind.toLowerCase() === saved.source_kind.toLowerCase() &&
              d.source_key.toLowerCase() === saved.source_key.toLowerCase() &&
              d.target_kind.toLowerCase() === saved.target_kind.toLowerCase() &&
              d.target_key.toLowerCase() === saved.target_key.toLowerCase()
            )
        ),
      ]
      return { ...saved }
    },
    async listCatalogDependencies(keyPrefix: string) {
      const p = keyPrefix.trim().toLowerCase()
      return dependencies
        .filter(
          (d) => !p || d.source_key.toLowerCase().startsWith(p) || d.target_key.toLowerCase().startsWith(p)
        )
        .map((d) => ({ ...d }))
    },
    async deleteCatalogDependency(id: string) {
      dependencies = dependencies.filter((d) => d.id !== id)
    },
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
    async listSavedQueries(serverID, databaseID, groupName, tag, onlyFavorites, search) {
      const needle = search.trim().toLowerCase()
      return savedQueries
        .filter(
          (q) =>
            (!serverID || q.server_id === serverID) &&
            (!databaseID || q.database_id === databaseID) &&
            (!groupName || q.group_name === groupName) &&
            (!tag || (q.tags ?? []).some((tg) => tg.toLowerCase() === tag.toLowerCase())) &&
            (!onlyFavorites || q.is_favorite) &&
            (!needle ||
              [q.title, q.description, q.sql_text, q.database_name].some((v) =>
                v.toLowerCase().includes(needle)
              ))
        )
        .map((q) => ({ ...q, tags: [...(q.tags ?? [])] }))
    },
    async saveSavedQuery(rec) {
      const saved: SavedQueryRecord = {
        ...rec,
        id: rec.id || `sq-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
        updated_at: rec.updated_at || new Date().toISOString(),
      }
      savedQueries = savedQueries.some((q) => q.id === saved.id)
        ? savedQueries.map((q) => (q.id === saved.id ? saved : q))
        : [saved, ...savedQueries]
      return { ...saved, tags: [...(saved.tags ?? [])] }
    },
    async deleteSavedQuery(id: string) {
      savedQueries = savedQueries.filter((q) => q.id !== id)
    },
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
    async listCatalogBookmarks(targetKind, groupName, tag, onlyFavorites, search) {
      const needle = search.trim().toLowerCase()
      return bookmarks
        .filter(
          (b) =>
            (!targetKind || b.target_kind.toLowerCase() === targetKind.toLowerCase()) &&
            (!groupName || b.group_name === groupName) &&
            (!tag || (b.tags ?? []).some((tg) => tg.toLowerCase() === tag.toLowerCase())) &&
            (!onlyFavorites || b.is_favorite) &&
            (!needle || [b.label, b.notes, b.group_name].some((v) => v.toLowerCase().includes(needle)))
        )
        .map((b) => ({ ...b, tags: [...(b.tags ?? [])] }))
    },
    async upsertCatalogBookmark(rec) {
      const saved: CatalogBookmarkRecord = {
        ...rec,
        id: rec.id || `bm-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
        updated_at: rec.updated_at || new Date().toISOString(),
      }
      bookmarks = [
        saved,
        ...bookmarks.filter(
          (b) =>
            !(
              b.target_kind.toLowerCase() === saved.target_kind.toLowerCase() &&
              b.target_id.toLowerCase() === saved.target_id.toLowerCase()
            )
        ),
      ]
      return { ...saved, tags: [...(saved.tags ?? [])] }
    },
    async deleteCatalogBookmark(targetKind: string, targetID: string) {
      bookmarks = bookmarks.filter(
        (b) =>
          !(
            b.target_kind.toLowerCase() === targetKind.toLowerCase() &&
            b.target_id.toLowerCase() === targetID.toLowerCase()
          )
      )
    },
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
    async searchLogbook(req) {
      return searchMockLogbook(snapshotLogbookState(), req)
    },
    async getLogbookOverview(serverID, databaseID) {
      return buildMockLogbookOverview(snapshotLogbookState(), serverID, databaseID)
    },
    async getUpdateSettings() {
      return {
        auto_check_updates: autoCheckUpdates,
        blocked_by_policy: Boolean(appStatus.enterprise_policy?.disable_update_checks),
        current_version: appStatus.app_version || '1.0.0-dev',
        install_mode: 'installed',
        repo_url: 'https://github.com/MscottB/TejonMap/releases',
      }
    },
    async setAutoCheckUpdates(enabled: boolean) {
      autoCheckUpdates = Boolean(enabled)
      return {
        auto_check_updates: autoCheckUpdates,
        blocked_by_policy: Boolean(appStatus.enterprise_policy?.disable_update_checks),
        current_version: appStatus.app_version || '1.0.0-dev',
        install_mode: 'installed',
        repo_url: 'https://github.com/MscottB/TejonMap/releases',
      }
    },
    async checkForUpdates() {
      return {
        current_version: appStatus.app_version || '1.0.0-dev',
        latest_version: appStatus.app_version || '1.0.0-dev',
        update_available: false,
        release_notes: '',
        release_url: 'https://github.com/MscottB/TejonMap/releases',
        published_at: '',
        installer_name: '',
        installer_size: 0,
        install_mode: 'installed',
        checked_at: new Date().toISOString(),
      }
    },
    async downloadAndInstallUpdate() {
      return {
        launched: true,
        target_version: appStatus.app_version || '1.0.0-dev',
        installer_name: 'TejonMap-setup.exe',
        sha256: '',
        install_mode: 'installed',
      }
    },
    async cancelUpdateDownload() {},
    async openReleasePage() {},
    async createDatabaseBaseline(req: CreateBaselineRequest): Promise<BaselineRecord> {
      const db = databases.find((d) => d.id === req.database_id)
      const srv = servers.find((s) => s.id === (req.server_id || db?.server_id))
      const now = new Date().toISOString()
      const id = `bl-${Date.now()}-${baselines.length + 1}`
      const serverName = srv?.name || 'MockServer'
      const dbName = db?.name || req.database_id || 'MockDB'
      const label = req.label?.trim() || `${dbName} — ${now.slice(0, 16).replace('T', ' ')}`
      const payload = {
        schema_version: 1,
        captured_at: now,
        server_name: serverName,
        engine: srv?.engine || 'mssql',
        engine_version: srv?.engine_version || '',
        database_name: dbName,
        owner: db?.owner || '',
        collation: db?.collation || '',
        size_mb: db?.size_mb || 0,
        objects: [],
        foreign_keys: [],
        routines: [],
        permissions: [],
        role_memberships: [],
        annotations: req.include_annotations
          ? annotations
              .filter((a) => a.target_key.toLowerCase().includes(dbName.toLowerCase()))
              .map((a) => ({
                target_kind: a.target_kind,
                target_key: a.target_key,
                relative_key: a.target_key,
                notes: a.notes,
                source: a.source,
                updated_at: a.updated_at,
              }))
          : [],
      }
      const rawLen = JSON.stringify(payload).length
      const rec: BaselineRecord = {
        id,
        server_id: srv?.id || req.server_id || '',
        database_id: db?.id || req.database_id,
        server_name: serverName,
        engine: srv?.engine || 'mssql',
        database_name: dbName,
        label,
        category: req.category || 'manual',
        notes: req.notes || '',
        created_at: now,
        schema_hash: '0'.repeat(56) + String(baselines.length + 1).padStart(8, '0'),
        content_hash: '1'.repeat(56) + String(baselines.length + 1).padStart(8, '0'),
        payload_bytes: Math.max(128, Math.round(rawLen * 0.4)),
        summary: {
          tables: payload.objects.length,
          views: 0,
          columns: 0,
          foreign_keys: 0,
          routines: 0,
          permissions: 0,
          role_memberships: 0,
          annotations: payload.annotations.length,
          uncompressed_bytes: rawLen,
        },
      }
      baselines = [{ baseline: rec, payload }, ...baselines]
      return { ...rec }
    },
    async listDatabaseBaselines(filter: BaselineFilter): Promise<BaselineRecord[]> {
      return baselines
        .map((b) => b.baseline)
        .filter((b) => {
          if (filter?.server_id && b.server_id !== filter.server_id) return false
          if (filter?.database_id && b.database_id !== filter.database_id) return false
          if (filter?.database_name && b.database_name.toLowerCase() !== filter.database_name.toLowerCase()) return false
          if (filter?.category && b.category !== filter.category) return false
          if (filter?.search?.trim()) {
            const q = filter.search.trim().toLowerCase()
            const hay = `${b.label} ${b.database_name} ${b.server_name} ${b.schema_hash}`.toLowerCase()
            if (!hay.includes(q)) return false
          }
          const createdDay = (b.created_at || '').slice(0, 10)
          if (filter?.created_from?.trim() && createdDay && createdDay < filter.created_from.trim().slice(0, 10)) {
            return false
          }
          if (filter?.created_to?.trim() && createdDay && createdDay > filter.created_to.trim().slice(0, 10)) {
            return false
          }
          return true
        })
    },
    async getDatabaseBaseline(id: string): Promise<BaselineDetail> {
      const found = baselines.find((b) => b.baseline.id === id)
      if (!found) throw new Error(`Baseline not found: ${id}`)
      return { baseline: { ...found.baseline }, payload: { ...found.payload } }
    },
    async updateDatabaseBaselineMeta(req: UpdateBaselineMetaRequest): Promise<BaselineRecord> {
      const idx = baselines.findIndex((b) => b.baseline.id === req.id)
      if (idx < 0) throw new Error(`Baseline not found: ${req.id}`)
      const prev = baselines[idx]!
      const updated: BaselineRecord = {
        ...prev.baseline,
        label: req.label.trim(),
        category: req.category || prev.baseline.category,
        notes: req.notes ?? '',
      }
      baselines = baselines.map((item, i) => (i === idx ? { ...item, baseline: updated } : item))
      return { ...updated }
    },
    async deleteDatabaseBaseline(id: string): Promise<void> {
      baselines = baselines.filter((b) => b.baseline.id !== id)
    },
    async compareDatabaseStates(req: CompareBaselinesRequest): Promise<DiffReport> {
      const resolveRef = (kind: string, id: string) => {
        if (kind === 'baseline') {
          const found = baselines.find((b) => b.baseline.id === id)
          if (found) {
            return {
              kind: 'baseline',
              id: found.baseline.id,
              label: found.baseline.label,
              server_name: found.baseline.server_name,
              engine: found.baseline.engine,
              database_name: found.baseline.database_name,
              captured_at: found.baseline.created_at,
              schema_hash: found.baseline.schema_hash,
              category: found.baseline.category,
            }
          }
        }
        const db = databases.find((d) => d.id === id)
        const srv = servers.find((s) => s.id === db?.server_id)
        return {
          kind,
          id,
          label: '',
          server_name: srv?.name || 'MockServer',
          engine: srv?.engine || 'mssql',
          database_name: db?.name || id,
          captured_at: db?.last_seen_at || new Date().toISOString(),
          schema_hash: '0'.repeat(64),
        }
      }
      const left = resolveRef(req.left_kind, req.left_id)
      const right = resolveRef(req.right_kind, req.right_id)
      return {
        left,
        right,
        options: { ...req.options },
        generated_at: new Date().toISOString(),
        summary: {
          total_changes: 0,
          breaking_count: 0,
          warning_count: 0,
          info_count: 0,
          objects_added: 0,
          objects_removed: 0,
          objects_modified: 0,
          objects_unchanged: 0,
          columns_added: 0,
          columns_removed: 0,
          columns_modified: 0,
          foreign_keys_added: 0,
          foreign_keys_removed: 0,
          routines_added: 0,
          routines_removed: 0,
          routines_modified: 0,
          routines_unchanged: 0,
          permissions_added: 0,
          permissions_removed: 0,
          permissions_modified: 0,
          memberships_added: 0,
          memberships_removed: 0,
          same_schema_hash: left.schema_hash === right.schema_hash,
          cross_database:
            left.database_name.toLowerCase() !== right.database_name.toLowerCase() ||
            left.server_name.toLowerCase() !== right.server_name.toLowerCase(),
          cross_engine: left.engine !== right.engine,
        },
        objects: [],
        foreign_keys: [],
        routines: [],
        permissions: [],
        role_memberships: [],
        notes: [],
      }
    },
    async formatDiffReport(req: FormatDiffReportRequest): Promise<string> {
      if (req.format === 'json') {
        return JSON.stringify({ left_id: req.left_id, right_id: req.right_id, redact_hosts: req.redact_hosts }, null, 2)
      }
      if (req.format === 'html') {
        return '<!DOCTYPE html><html><body><h1>TejonMap Diff Report</h1></body></html>'
      }
      return `# TejonMap Diff Report\n- 0 data rows included · Hosts anonymized: ${req.redact_hosts}\n`
    },
    async getExecutionCascade(req: CascadeRequest): Promise<CascadeResult> {
      return {
        root_id: req.root_id,
        root_kind: req.root_kind,
        server_id: servers[0]?.id || '',
        server_name: servers[0]?.name || 'MockServer',
        engine: servers[0]?.engine || 'mssql',
        direction: req.direction || 'downstream',
        max_depth: req.max_depth || 4,
        writes_only: Boolean(req.writes_only),
        nodes: [],
        edges: [],
        impacted_apps: [],
        summary: {
          total_nodes: 0,
          total_edges: 0,
          max_depth_reached: 0,
          tables_affected: 0,
          triggers_hit: 0,
          routines_hit: 0,
          cross_db_hops: 0,
          cycles_detected: 0,
          dynamic_sql_count: 0,
          encrypted_count: 0,
          impacted_apps_count: 0,
          truncated: false,
        },
      }
    },
    async matchDatabasesByIdentifiers(req: MatchDatabasesRequest): Promise<MatchDatabasesResult> {
      const terms = req.raw_terms
        .split(/[\s,;]+/)
        .map((s) => s.trim())
        .filter(Boolean)
      return {
        terms,
        candidates: [],
      }
    },
    async listApplications(_filter: ApplicationFilter): Promise<ApplicationRecord[]> {
      return []
    },
    async saveApplication(req: SaveApplicationRequest): Promise<ApplicationRecord> {
      const now = new Date().toISOString()
      return {
        id: req.id || `app-${Date.now()}`,
        name: req.name,
        slug: req.name.toLowerCase().replace(/[^a-z0-9]+/g, '-'),
        kind: req.kind || 'application',
        environment: req.environment || '',
        criticality: req.criticality || 'medium',
        lifecycle: req.lifecycle || 'active',
        owner: req.owner || '',
        repo_url: req.repo_url || '',
        tags: req.tags || [],
        notes: req.notes || '',
        asset_count: 0,
        created_at: now,
        updated_at: now,
      }
    },
    async deleteApplication(_id: string): Promise<void> {},
    async getApplicationDetail(id: string): Promise<ApplicationDetailView> {
      const now = new Date().toISOString()
      return {
        application: {
          id,
          name: 'Mock App',
          slug: 'mock-app',
          kind: 'application',
          environment: 'production',
          criticality: 'medium',
          lifecycle: 'active',
          owner: '',
          repo_url: '',
          tags: [],
          notes: '',
          asset_count: 0,
          created_at: now,
          updated_at: now,
        },
        assets: [],
        summary: {
          total_assets: 0,
          server_count: 0,
          database_count: 0,
          object_count: 0,
          routine_count: 0,
          principal_count: 0,
          external_count: 0,
          unresolved_count: 0,
          shared_asset_count: 0,
        },
      }
    },
    async saveApplicationAssets(req: SaveApplicationAssetsRequest): Promise<ApplicationAssetRecord[]> {
      const now = new Date().toISOString()
      return req.items.map((it, idx) => ({
        id: `aa-${idx}`,
        application_id: req.application_id,
        asset_kind: it.asset_kind,
        asset_key: it.asset_key,
        display_name: it.display_name || it.asset_key,
        usage_role: it.usage_role || 'uses',
        notes: it.notes || '',
        created_at: now,
        updated_at: now,
      }))
    },
    async deleteApplicationAsset(_id: string): Promise<void> {},
    async unlinkApplicationAsset(_applicationID: string, _assetKind: string, _assetKey: string): Promise<void> {},
    async listApplicationsForAsset(_assetKind: string, _assetKey: string): Promise<ApplicationRecord[]> {
      return []
    },
    async listAllApplicationAssetLinks() {
      return []
    },
    async migrateBookmarkAppLabelsToApplications() {
      return {
        found_bookmarks: 0,
        created_apps: 0,
        linked_assets: 0,
        cleaned_bookmarks: 0,
        skipped_bookmarks: 0,
      }
    },
    async suggestApplicationAssets(_appID: string): Promise<ApplicationAssetSuggestion[]> {
      return []
    },
    async getApplicationCoverageMatrix(): Promise<ApplicationCoverageReport> {
      return {
        total_applications: 0,
        total_mapped_assets: 0,
        shared_assets_count: 0,
        total_user_databases: 0,
        covered_user_databases: 0,
        uncovered_user_databases: 0,
        by_kind: {},
        by_environment: {},
        by_criticality: {},
        by_lifecycle: {},
        shared_assets: [],
        unmapped_databases: [],
      }
    },
    async formatApplicationReport(appID: string, format: string): Promise<string> {
      return format === 'json' ? JSON.stringify({ id: appID }, null, 2) : `# Application ${appID}\n`
    },
    async discoverContextRelations(_req) {
      return {
        related_tables: [],
        missing_routine_tables: [],
        related_routines: [],
        related_queries: [],
        relations: [],
        dismissed_count: 0,
      }
    },
    async confirmVirtualRelation(req) {
      return {
        id: `vrel-${Date.now()}`,
        source_kind: 'column',
        source_key: `${req.server_id}/${req.database_name}/${req.src_object_name}.${req.src_column}`,
        target_kind: 'column',
        target_key: `${req.server_id}/${req.database_name}/${req.dst_object_name}.${req.dst_column}`,
        dep_type: 'virtual_fk',
        notes: req.notes || '',
        source: 'virtual_fk',
        created_at: new Date().toISOString(),
        updated_at: new Date().toISOString(),
      }
    },
    async dismissInferredRelation(_relationKey: string): Promise<void> {},
    async resetDismissedRelations(): Promise<void> {},
    async resolveCatalogLabels(_req) {
      return {}
    },
    async listServerDatabaseActivity() {
      return {}
    },
    async listReportPresets() {
      return []
    },
    async saveReportPreset(req) {
      const now = new Date().toISOString()
      return {
        id: req.id || `mock-rp-${Date.now()}`,
        name: req.name,
        description: req.description ?? '',
        config_json: JSON.stringify(req.config),
        created_at: now,
        updated_at: now,
      }
    },
    async deleteReportPreset(_id: string) {},
    async getReportCatalogMeta() {
      const srvById = new Map(servers.map((s) => [s.id, s]))
      const dbOptions = databases.map((d) => ({
        id: d.id,
        server_id: d.server_id,
        server_name: srvById.get(d.server_id)?.name ?? d.server_id,
        engine: srvById.get(d.server_id)?.engine ?? 'mssql',
        name: d.name,
        state: d.state,
        operational_status: 'unclassified',
        size_mb: d.size_mb ?? 0,
        has_app: false,
        app_names: '',
        is_favorite: false,
        is_system: false,
      }))
      return {
        servers: servers.map((s) => ({
          id: s.id,
          name: s.name,
          engine: s.engine,
          database_count: databases.filter((d) => d.server_id === s.id).length,
          total_size_mb: databases
            .filter((d) => d.server_id === s.id)
            .reduce((acc, d) => acc + (d.size_mb ?? 0), 0),
        })),
        databases: dbOptions,
        applications: [],
        bookmark_groups: [],
        workspace_name: 'Mock',
        enforce_host_redaction: Boolean(appStatus.enterprise_policy?.enforce_host_redaction),
      }
    },
    async previewCustomReport(req) {
      return {
        summary: {
          servers_count: servers.length,
          databases_count: databases.length,
          tables_count: 0,
          total_size_mb: databases.reduce((acc, d) => acc + (d.size_mb ?? 0), 0),
          data_mb: 0,
          index_mb: 0,
          log_mb: 0,
          free_mb: 0,
          identified_db_count: 0,
          identified_size_mb: 0,
          unmapped_db_count: databases.length,
          unmapped_size_mb: databases.reduce((acc, d) => acc + (d.size_mb ?? 0), 0),
          cleanup_candidate_count: 0,
          cleanup_candidate_mb: 0,
          reclaimable_free_and_log_mb: 0,
          blocker_count: 0,
          redacted: Boolean(req.branding.redact_hosts || appStatus.enterprise_policy?.enforce_host_redaction),
          policy_forced_redaction: Boolean(appStatus.enterprise_policy?.enforce_host_redaction),
          generated_at: new Date().toISOString(),
        },
        data: {
          databases: [],
          top_tables: [],
          blockers: [],
          dependencies: [],
          accounts: [],
          cleanup: [],
          total_databases: 0,
          total_top_tables: 0,
          total_blockers: 0,
          total_dependencies: 0,
          total_accounts: 0,
          total_cleanup: 0,
        },
        scope_label: 'Mock',
        preview_limit: 100,
      }
    },
    async generateCustomReport(req) {
      const format = req.branding.format || 'html'
      const content =
        format === 'html'
          ? '<!DOCTYPE html><html><body><h1>TejonMap Mock Report</h1></body></html>'
          : format === 'csv'
            ? '\uFEFFDatabase,Size_MB\r\n'
            : '# TejonMap Mock Report\n'
      return {
        format,
        content,
        suggested_filename: `tejonmap-report.${format === 'markdown' ? 'md' : format}`,
        byte_size: content.length,
        summary: {
          servers_count: servers.length,
          databases_count: databases.length,
          tables_count: 0,
          total_size_mb: 0,
          data_mb: 0,
          index_mb: 0,
          log_mb: 0,
          free_mb: 0,
          identified_db_count: 0,
          identified_size_mb: 0,
          unmapped_db_count: 0,
          unmapped_size_mb: 0,
          cleanup_candidate_count: 0,
          cleanup_candidate_mb: 0,
          reclaimable_free_and_log_mb: 0,
          blocker_count: 0,
          redacted: Boolean(req.branding.redact_hosts || appStatus.enterprise_policy?.enforce_host_redaction),
          policy_forced_redaction: Boolean(appStatus.enterprise_policy?.enforce_host_redaction),
          generated_at: new Date().toISOString(),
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
