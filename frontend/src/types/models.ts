export type EngineKind = 'mssql' | 'postgres' | 'mysql' | 'mariadb' | 'oracle'
export type AuthMode = 'sql' | 'windows_sspi' | 'windows_ntlm' | 'pg_password'
export type TLSMode = 'disable' | 'true' | 'strict' | 'legacy_tls10'
export type AuditStatus = '' | 'green' | 'amber' | 'red'
export type AmberDurationMode = 'single_scan' | '24h' | '7d'
export type EnterprisePolicySource =
  | 'none'
  | 'registry'
  | 'file'
  | 'registry+file'
  | 'invalid_file_failsafe'
export type ConflictPolicy = 'reject_downgrade' | 'keep_newer' | 'force_overwrite'
export type AnnotationStrategy = 'combine' | 'keep_newer' | 'overwrite'
export type BundleImportMode = 'merge' | 'separate_workspace'
export type ExportFormat = 'markdown' | 'mschema' | 'mermaid' | 'json'
export type RoutineExportMode = 'full' | 'summary'

export interface EnterprisePolicy {
  active: boolean
  source: EnterprisePolicySource | string
  organization_name?: string
  block_amber_override: boolean
  disable_adhoc_queries: boolean
  require_ticket_for_amber: boolean
  require_tls_strict: boolean
  disable_remote_ai: boolean
  enforce_host_redaction: boolean
  disable_update_checks?: boolean
  warning?: string
}

export interface AppStatus {
  disclaimer_accepted: boolean
  disclaimer_accepted_at: string
  eula_version?: string
  passphrase_enabled: boolean
  vault_unlocked: boolean
  app_version?: string
  git_commit?: string
  build_date?: string
  locale?: string
  active_workspace_id?: string
  active_workspace_name?: string
  enterprise_policy?: EnterprisePolicy
}

export interface WorkspaceInfo {
  id: string
  name: string
  is_default: boolean
  is_active: boolean
  source_author?: string
  source_exported_at?: string
  imported_at?: string
  source_file_name?: string
  content_sha256?: string
  server_count: number
  annotation_count: number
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
  ro_override_mode?: AmberDurationMode | string
  ro_override_expires_at?: string
  ro_override_reason?: string
  ro_override_ticket?: string
  ro_override_actor?: string
  ro_override_accepted_at?: string
  ro_override_audit_codes?: string[]
  ro_override_expired?: boolean
  last_audit_status: AuditStatus
  last_audit_json: string
  last_scanned_at: string
  database_count: number
  total_size_mb?: number
  unmeasured_db_count?: number
  last_scan_failed_dbs?: string[]
  scanning: boolean
}

export interface GrantAmberOverrideRequest {
  server_id: string
  confirm_server_name: string
  duration_mode: AmberDurationMode
  reason: string
  ticket_id: string
  responsibility_accepted: boolean
}

export interface SecurityAuditRecord {
  seq: number
  id: string
  occurred_at: string
  event_type: string
  severity: 'info' | 'warning' | 'critical' | string
  workspace_id: string
  actor_os: string
  server_id: string
  server_name: string
  database_name: string
  summary: string
  details_json: string
  prev_hash: string
  entry_hash: string
}

export interface SecurityAuditFilter {
  server_id?: string
  event_type?: string
  severity?: string
  search?: string
  limit?: number
  offset?: number
}

export interface SecurityAuditPage {
  entries: SecurityAuditRecord[]
  total: number
}

export interface SecurityAuditVerification {
  valid: boolean
  total_entries: number
  first_broken_seq: number
  detail: string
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
  scope?: string
  database?: string
}

export interface AuditReport {
  status: AuditStatus
  audited_at?: string
  engine_version: string
  engine_major_version: number
  engine_edition: string
  issues: AuditIssue[]
  warnings: string[]
  recommended_ro_script: string
}

export type ScanLoadProfile = 'ultra_low' | 'standard'

export interface StartScanRequest {
  server_id: string
  ephemeral_password: string
  load_profile?: ScanLoadProfile
  include_system_dbs?: boolean
  target_databases?: string[]
  force_full_scan?: boolean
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
  paused?: boolean
  load_profile?: string
  objects_so_far?: number
  routines_so_far?: number
  unchanged_count?: number
  skipped_count?: number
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
  unchanged_count?: number
  skipped_count?: number
  failed_databases?: string[]
}

export interface AIProviderConfig {
  enabled: boolean
  provider_id: string
  base_url: string
  model: string
  timeout_seconds?: number
  response_language?: string
}

export interface AIConfigView extends AIProviderConfig {
  has_api_key: boolean
  saved_key_providers?: string[]
}

export interface AIConnectionTestResult {
  ok: boolean
  status_code?: number
  latency_ms: number
  provider_id: string
  endpoint: string
  model: string
  model_verified: boolean
  available_models?: string[]
  error_code?: string
  message: string
  hint?: string
}

export interface ExportBundleRequest {
  exported_by: string
  passphrase: string
  anonymize_hosts: boolean
  include_baselines?: boolean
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
  dependencies_added?: number
  dependencies_updated?: number
  bookmarks_added?: number
  bookmarks_updated?: number
  saved_queries_added?: number
  saved_queries_updated?: number
  baselines_added?: number
  baselines_skipped?: number
  applications_added?: number
  applications_updated?: number
}

export interface PackageSummary {
  servers: number
  databases: number
  objects: number
  routines: number
  annotations: number
  dependencies: number
  manual_links: number
  presets: number
  bookmarks: number
  saved_queries: number
  baselines?: number
  applications?: number
}

export interface ServerMatchCandidate {
  bundle_server_id: string
  bundle_server_name: string
  bundle_engine: string
  bundle_host: string
  bundle_database_names?: string[]
  suggested_local_server_id?: string
  suggested_local_name?: string
  match_reason: 'exact_id' | 'endpoint' | 'databases' | 'name' | 'new' | string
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
  package_summary?: PackageSummary
  server_matches?: ServerMatchCandidate[]
  annotation_collisions?: number
  conflicts?: ImportConflict[]
  warnings?: string[]
  blocked_reason?: string
}

export interface PreviewBundleRequest {
  passphrase: string
  server_mapping?: Record<string, string>
  annotation_strategy?: AnnotationStrategy
}

export interface ImportTeamBundleRequest {
  passphrase: string
  expected_sha256: string
  import_mode: BundleImportMode
  workspace_name?: string
  policy?: ConflictPolicy
  annotation_strategy?: AnnotationStrategy
  server_mapping?: Record<string, string>
}

export interface ImportBundleResult {
  preview: ImportPreview
  workspace?: WorkspaceInfo
  switched_workspace: boolean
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
  available_unmapped_count?: number
  available_session_bridge_count?: number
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
  server_id?: string
  server_name?: string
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

export type SearchMatchMode = 'contains' | 'exact'

export interface SearchCatalogRequest {
  query: string
  match_mode: SearchMatchMode
}

export interface SearchResults {
  query: string
  match_mode?: SearchMatchMode
  objects: SearchObjectHit[]
  columns: SearchColumnHit[]
  routines: SearchRoutineHit[]
  annotations: AnnotationRecord[]
  search_cap?: number
  objects_truncated?: boolean
  columns_truncated?: boolean
  routines_truncated?: boolean
  annotations_truncated?: boolean
}

export interface ColumnFKRef {
  constraint_name: string
  direction: 'outgoing' | 'incoming' | string
  object_id: string
  schema_name: string
  object_name: string
  object_type: string
  column_name: string
  row_estimate: number
  descriptive_columns?: string[]
}

export interface ColumnLookupCandidate {
  server_id: string
  server_name: string
  database_id: string
  database_name: string
  object_id: string
  schema_name: string
  object_name: string
  object_type: string
  matched_column: string
  matched_column_type: string
  matched_column_is_pk: boolean
  row_estimate: number
  same_database: boolean
  descriptive_columns?: string[]
  reason: 'routine_join' | 'same_column_pk' | 'table_name_match' | string
  confidence: 'high' | 'medium' | 'low' | string
  via_routine?: string
}

export interface ColumnSharedHit {
  server_id: string
  server_name: string
  database_id: string
  database_name: string
  object_id: string
  schema_name: string
  object_name: string
  object_type: string
  column_name: string
  data_type: string
  is_pk: boolean
  description: string
  same_database: boolean
  same_server: boolean
}

export interface ColumnRoutineUsageHit extends RoutineHit {
  direct_table_match: boolean
}

export interface ColumnUsageReport {
  server_id: string
  server_name: string
  database_id: string
  database_name: string
  object_id: string
  schema_name: string
  object_name: string
  column: ColumnRecord
  annotations: AnnotationRecord[]
  outgoing_fks: ColumnFKRef[]
  incoming_fks: ColumnFKRef[]
  lookup_candidates: ColumnLookupCandidate[]
  shared_columns: ColumnSharedHit[]
  total_shared_columns: number
  routine_hits: ColumnRoutineUsageHit[]
  total_routine_hits: number
}

export interface ObjectDetail {
  object: DBObjectRecord
  database: DatabaseRecord
  server: ServerView
  columns: ColumnRecord[]
  foreign_keys: ForeignKeyRecord[]
  annotations: AnnotationRecord[]
  annotation_key?: string
  column_annotation_keys?: Record<string, string>
  usage?: ObjectUsageStat | null
  usage_captured?: boolean
  usage_stats_since?: string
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
  /** How the access arises. For implicit_role and superuser the permission is synthetic. */
  scope?: 'object' | 'schema' | 'database' | 'server' | 'implicit_role' | 'superuser' | string
  /** SQL Server login listed because a database user of the same name holds the access. */
  linked_by_name?: boolean
}

export interface TargetAccessView {
  server_id: string
  db_name: string
  object_name: string
  object_kind?: 'object' | 'routine' | string
  entries: TargetAccessEntry[]
}

export interface DatabaseCatalogView {
  database: DatabaseRecord
  objects: DBObjectRecord[]
  routines: RoutineRecord[]
  foreign_keys?: ForeignKeyRecord[]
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
  saved_query_ids?: string[]
  include_permissions: boolean
  include_inferred_relations?: boolean
  routine_mode?: RoutineExportMode
  omit_target_keys?: boolean
  domain_rules?: string
  user_goal?: string
  format: ExportFormat
  redact_hosts: boolean
  prompt_prefix?: string
}

export interface ResolveLabelsRequest {
  server_ids?: string[]
  database_ids?: string[]
  object_ids?: string[]
  routine_ids?: string[]
  saved_query_ids?: string[]
}

export interface SavedQueryRecord {
  id: string
  server_id: string
  database_id: string
  database_name: string
  title: string
  description: string
  sql_text: string
  group_name: string
  tags: string[]
  is_favorite: boolean
  related_routine_id: string
  recommended_account: string
  created_at: string
  updated_at: string
}

export interface ExecuteReadOnlyQueryRequest {
  run_id?: string
  server_id: string
  database_name: string
  sql_text: string
  ephemeral_password: string
  max_rows: number
}

export interface ReadOnlyQueryResult {
  columns: string[]
  column_types?: string[]
  rows: unknown[][]
  row_count: number
  truncated: boolean
  max_rows: number
  duration_ms: number
  database: string
}

export interface ExportReadOnlyQueryRequest {
  export_id: string
  server_id: string
  database_name: string
  sql_text: string
  ephemeral_password: string
  selected_columns: string[]
  format: 'csv' | 'tsv' | 'json' | 'md' | string
  default_filename: string
}

export interface ExportReadOnlyQueryResult {
  export_id: string
  file_path: string
  format: string
  row_count: number
  truncated?: boolean
  duration_ms: number
  database: string
  cancelled: boolean
}

export interface QueryExportProgressEvent {
  export_id: string
  row_count: number
  done: boolean
}

export interface CatalogBookmarkRecord {
  id: string
  target_kind: string
  target_id: string
  server_id: string
  database_id: string
  label: string
  group_name: string
  tags: string[]
  is_favorite: boolean
  recommended_account: string
  notes: string
  created_at: string
  updated_at: string
  size_mb?: number
  storage_data_mb?: number
  storage_index_mb?: number
  storage_log_mb?: number
  storage_lob_mb?: number
  storage_free_mb?: number
}

export interface SmartContextRequest {
  query: string
  mode?: 'query' | 'sql_code'
  server_id: string
  database_id: string
  token_budget: number
  include_fk_neighbors: boolean
  include_inferred_relations?: boolean
  include_routines: boolean
  include_saved_queries: boolean
}

export interface ContextRelationDiscoveryRequest {
  object_ids: string[]
  routine_ids: string[]
  saved_query_ids?: string[]
}

export interface RelatedTableSuggestion {
  id: string
  label: string
  database_id: string
  database_name: string
  server_id: string
  group:
    | 'fk_parent'
    | 'fk_child'
    | 'virtual'
    | 'routine_join'
    | 'query_join'
    | 'pk_match'
    | 'name_match'
    | 'routine_table'
    | string
  confidence: string
  evidence: string
  access_kind?: string
}

export interface RelatedRoutineSuggestion {
  id: string
  label: string
  routine_type: string
  database_id: string
  database_name: string
  reason: 'references_table' | 'called_by_routine' | 'calls_routine' | string
  evidence: string
}

export interface RelatedQuerySuggestion {
  id: string
  title: string
  database_id: string
  database_name: string
  matched_table: string
}

export interface ContextRelationEdge {
  key: string
  server_id: string
  database_id: string
  database_name: string
  src_object_id: string
  src_object_name: string
  src_column: string
  dst_object_id: string
  dst_object_name: string
  dst_column: string
  source: string
  confidence: string
  evidence: string
  join_snippet?: string
  confirmed: boolean
  dependency_id?: string
}

export interface ContextRelationDiscoveryResult {
  related_tables: RelatedTableSuggestion[]
  missing_routine_tables: RelatedTableSuggestion[]
  related_routines: RelatedRoutineSuggestion[]
  related_queries: RelatedQuerySuggestion[]
  relations: ContextRelationEdge[]
  dismissed_count: number
  warnings?: string[]
}

export interface VirtualRelationRequest {
  relation_key: string
  server_id: string
  database_name: string
  src_object_name: string
  src_column: string
  dst_object_name: string
  dst_column: string
  notes: string
}

export interface SmartContextHit {
  kind: 'object' | 'routine' | 'saved_query' | string
  id: string
  label: string
  server_id: string
  database_id: string
  database_name: string
  reason: string
  score: number
  estimated_tokens: number
}

export interface SmartContextResult {
  query: string
  server_ids: string[]
  database_ids: string[]
  object_ids: string[]
  routine_ids: string[]
  saved_query_ids: string[]
  labels: Record<string, string>
  items: SmartContextHit[]
  estimated_tokens: number
  token_budget: number
  omitted_count: number
  identifiers_truncated?: boolean
  total_identifiers_input?: number
  max_identifiers?: number
}

export interface PrivacySummary {
  row_data_included: boolean
  secrets_redacted: boolean
  secrets_redaction_scope?: string
  hosts_anonymized: boolean
}

export interface ExportItemWeight {
  kind: 'object' | 'routine' | 'saved_query' | 'link' | string
  id: string
  label: string
  estimated_tokens: number
  percent: number
}

export interface ExportHealth {
  total_tables: number
  total_routines: number
  tables_with_notes: number
  declared_fk_count: number
  inferred_rel_count: number
  routine_token_pct: number
  routine_mode: RoutineExportMode | string
}

export interface ExportResult {
  content: string
  char_count: number
  estimated_tokens: number
  privacy_summary: PrivacySummary
  item_weights?: ExportItemWeight[]
  health?: ExportHealth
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

export interface CatalogDependencyRecord {
  id: string
  source_kind: 'database' | 'object' | 'column' | string
  source_key: string
  target_kind: 'server' | 'database' | 'object' | 'column' | 'external' | string
  target_key: string
  notes: string
  source: string
  updated_at: string
}

export interface UpsertCatalogDependencyRequest {
  source_kind: string
  source_key: string
  target_kind: string
  target_key: string
  notes: string
}

export interface AskAIRequest {
  question: string
  server_id: string
  database_id: string
  selection?: ExportRequest
  redact_hosts: boolean
}

export interface AskAIUsedEntity {
  kind: string
  id: string
  label: string
}

export interface AskAIResult {
  answer: string
  used: AskAIUsedEntity[]
  privacy_summary: PrivacySummary
  target_host: string
  truncated: boolean
}

export type LogbookEntityKind =
  | 'server'
  | 'database'
  | 'object'
  | 'column'
  | 'routine'
  | 'saved_query'

export type LogbookDocStatus =
  | ''
  | 'all'
  | 'documented'
  | 'human_only'
  | 'ai_draft'
  | 'undocumented'

export type LogbookSortBy = '' | 'relevance' | 'updated_desc' | 'name_asc'

export type LogbookMatchField =
  | 'name'
  | 'human_note'
  | 'ai_draft'
  | 'native_desc'
  | 'dependency'
  | 'marker'
  | 'column_meta'
  | 'definition'

export interface LogbookSearchRequest {
  query?: string
  server_id?: string
  database_id?: string
  kinds?: Array<LogbookEntityKind | string>
  doc_status?: LogbookDocStatus | string
  marker?: string
  has_dependencies?: boolean
  schema_name?: string
  data_type?: string
  match_in?: Array<LogbookMatchField | string>
  sort_by?: LogbookSortBy | string
  limit?: number
  offset?: number
}

export interface LogbookHighlightSegment {
  text: string
  match: boolean
}

export interface LogbookSearchHit {
  kind: LogbookEntityKind | string
  canonical_key: string
  title: string
  breadcrumb: string
  server_id: string
  server_name: string
  database_id: string
  database_name: string
  object_id: string
  schema_name: string
  object_name: string
  column_name: string
  routine_id: string
  routine_type: string
  saved_query_id: string
  data_type: string
  doc_status: 'documented' | 'undocumented' | string
  has_human_note: boolean
  has_ai_draft: boolean
  human_note_preview: string
  native_description: string
  marker: string
  db_status?: string
  outgoing_dep_count: number
  incoming_dep_count: number
  updated_at: string
  matched_fields: Array<LogbookMatchField | string>
  snippet_field: LogbookMatchField | string
  snippet_segments: LogbookHighlightSegment[]
  score: number
}

export interface LogbookSearchFacets {
  by_kind: Record<string, number>
  by_marker: Record<string, number>
  documented_count: number
  undocumented_count: number
  schemas: string[]
}

export interface LogbookSearchResult {
  query: string
  total: number
  has_more: boolean
  relaxed_match: boolean
  took_ms: number
  items: LogbookSearchHit[]
  facets: LogbookSearchFacets
}

export interface LogbookDependencySummary {
  id: string
  source_kind: string
  source_key: string
  source_label: string
  target_kind: string
  target_key: string
  target_label: string
  is_external: boolean
  notes: string
  updated_at: string
}

export interface DatabaseStorageInfo {
  data_mb?: number
  index_mb?: number
  log_mb?: number
  data_free_mb?: number
  measured_at?: string
}

export interface ObjectStorageInfo {
  total_mb?: number
  data_mb?: number
  index_mb?: number
  lob_mb?: number
  data_free_mb?: number
  col_avg_width?: Record<string, number>
}

export interface LogbookObjectSizeItem {
  object_id: string
  schema_name: string
  object_name: string
  object_type: string
  row_estimate: number
  total_mb: number
  data_mb?: number
  index_mb?: number
  lob_mb?: number
  data_free_mb?: number
}

export type DatabaseActivityVerdict =
  | 'active'
  | 'quiet'
  | 'active_no_date'
  | 'short_window'
  | 'unknown'

export interface DatabaseActivitySummary {
  verdict: DatabaseActivityVerdict
  last_activity_at?: string
  last_read_at?: string
  last_write_at?: string
  ddl_modified_at?: string
  activity_source?: 'native' | 'delta' | 'sessions' | 'counters' | string
  days_since_activity: number
  observation_since?: string
  observation_days: number
  stats_since?: string
  captured_at?: string
  restarted_after_last_use?: boolean
  read_ops: number
  write_ops: number
  active_sessions: number
  inbound_refs: number
}

export interface LogbookDatabaseSummary {
  server_id: string
  server_name: string
  server_engine: string
  database_id: string
  database_name: string
  canonical_key: string
  human_note: string
  has_ai_draft: boolean
  marker: string
  db_status?: string
  database_state?: string
  size_mb?: number
  size_measured?: boolean
  storage?: DatabaseStorageInfo
  object_count: number
  routine_count: number
  documented_objects: number
  documented_columns: number
  documented_routines: number
  saved_query_count: number
  outgoing_dep_count: number
  incoming_dep_count: number
  updated_at: string
  activity?: DatabaseActivitySummary
}

export interface LogbookDocumentedColumnItem {
  column_id: string
  canonical_key: string
  column_name: string
  data_type: string
  is_pk: boolean
  is_nullable: boolean
  default_expr: string
  check_or_enum_values: string
  human_note: string
  ai_drafts: AnnotationRecord[]
  has_ai_draft: boolean
  native_description: string
  marker: string
  updated_at: string
  outgoing_deps: LogbookDependencySummary[]
  incoming_deps: LogbookDependencySummary[]
}

export interface LogbookDocumentedObjectItem {
  object_id: string
  canonical_key: string
  schema_name: string
  object_name: string
  object_type: string
  title: string
  self_documented: boolean
  human_note: string
  ai_drafts: AnnotationRecord[]
  has_ai_draft: boolean
  native_description: string
  marker: string
  updated_at: string
  outgoing_deps: LogbookDependencySummary[]
  incoming_deps: LogbookDependencySummary[]
  annotated_columns: LogbookDocumentedColumnItem[]
}

export interface LogbookDocumentedRoutineItem {
  routine_id: string
  canonical_key: string
  schema_name: string
  routine_name: string
  title: string
  routine_type: string
  signature: string
  is_encrypted: boolean
  human_note: string
  ai_drafts: AnnotationRecord[]
  has_ai_draft: boolean
  native_description: string
  marker: string
  updated_at: string
  outgoing_deps: LogbookDependencySummary[]
  incoming_deps: LogbookDependencySummary[]
}

export interface LogbookDatabaseDetail {
  server_id: string
  server_name: string
  server_engine: string
  database_id: string
  database_name: string
  canonical_key: string
  human_note: string
  ai_drafts: AnnotationRecord[]
  marker: string
  db_status?: string
  database_state?: string
  size_mb?: number
  size_measured?: boolean
  storage?: DatabaseStorageInfo
  top_objects_by_size?: LogbookObjectSizeItem[]
  total_objects: number
  total_routines: number
  documented_object_count: number
  documented_column_count: number
  documented_routine_count: number
  undocumented_object_count: number
  undocumented_routine_count: number
  documented_objects: LogbookDocumentedObjectItem[]
  documented_routines: LogbookDocumentedRoutineItem[]
  database_dependencies: LogbookDependencySummary[]
  incoming_dependencies: LogbookDependencySummary[]
  saved_queries: SavedQueryRecord[]
  activity?: DatabaseActivitySummary
}

export interface LogbookOverview {
  databases: LogbookDatabaseSummary[]
  active_database: LogbookDatabaseDetail | null
}

export type UpdateInstallMode = 'installed' | 'portable' | 'unsupported'

export interface UpdateSettings {
  auto_check_updates: boolean
  blocked_by_policy: boolean
  current_version: string
  install_mode: UpdateInstallMode | string
  repo_url: string
}

export interface UpdateCheckResult {
  current_version: string
  latest_version: string
  update_available: boolean
  release_notes: string
  release_url: string
  published_at: string
  installer_name: string
  installer_size: number
  install_mode: UpdateInstallMode | string
  checked_at: string
}

export interface UpdateProgressEvent {
  phase: 'downloading' | 'verifying' | 'launching' | string
  percent: number
  downloaded_bytes: number
  total_bytes: number
}

export interface UpdateActionResult {
  launched: boolean
  target_version: string
  installer_name: string
  sha256: string
  install_mode: UpdateInstallMode | string
}

export interface PrincipalCustody {
  assigned_to: string
  owner_area?: string
  ticket_ref?: string
  granted_at?: string
  purpose?: string
  notes?: string
  updated_at?: string
}

export interface SavePrincipalCustodyRequest {
  server_id: string
  database_name: string
  principal_name: string
  assigned_to: string
  owner_area: string
  ticket_ref: string
  granted_at: string
  purpose: string
  notes: string
  clear_source_key?: string
}

export interface AccessLimitation {
  code: string
  severity: 'amber' | 'red' | 'info' | string
  scope: string
  message: string
  remediation_sql?: string
}

export interface AccessVisibilityStatus {
  level: 'full' | 'partial' | 'restricted' | 'unscanned' | string
  can_scan_principals: boolean
  can_scan_permissions: boolean
  can_scan_sessions: boolean
  last_scanned_at: string
  limitations: AccessLimitation[]
  warnings: string[]
}

export interface AccessGovernanceSummary {
  total_accounts: number
  total_roles?: number
  duplicate_rows?: number
  system_principals: number
  admin_accounts: number
  write_accounts: number
  execute_accounts: number
  read_only_accounts: number
  disabled_accounts: number
  documented_accounts: number
  undocumented_accounts: number
}

export interface AccessAccountSummary {
  principal: PrincipalRecord
  database_name: string
  is_system: boolean
  is_role?: boolean
  linked_login_id?: string
  linked_db_user_count?: number
  possible_login_id?: string
  possible_login_name?: string
  member_count?: number
  login_blocked?: boolean
  assumable_roles?: string[]
  access_level: 'admin' | 'write' | 'execute' | 'read' | 'no_login' | 'deny_only' | 'none' | string
  database_levels?: Record<string, string>
  inherited_roles: string[]
  databases: string[]
  routine_count: number
  object_count: number
  permission_count: number
  deny_count?: number
  active_session_count: number
  observed_apps: string[]
  custody_key: string
  custody?: PrincipalCustody | null
  custody_inherited?: boolean
  custody_source_key?: string
  custody_source_database?: string
  custody_source_principal?: string
}

export interface AccessGovernanceReport {
  server_id: string
  server_name: string
  engine: string
  visibility: AccessVisibilityStatus
  summary: AccessGovernanceSummary
  databases: DatabaseRecord[]
  accounts: AccessAccountSummary[]
}

export interface PrincipalDatabaseAccess {
  database_id: string
  database_name: string
  access_level: string
  roles: string[]
  permission_count: number
  routine_count: number
  write_permission_count: number
  deny_count: number
}

export interface PrincipalRoutineAccess {
  database_id: string
  database_name: string
  routine_id: string
  schema_name: string
  routine_name: string
  routine_type: string
  permission_name: string
  state: string
  via_role?: string
  association_kind: 'direct_permission' | 'role_permission' | 'schema_permission' | 'execute_as' | string
}

export interface PrincipalObjectAccess {
  database_id: string
  database_name: string
  scope_type: string
  object_name: string
  object_type: string
  permission_name: string
  state: string
  via_role?: string
  is_write: boolean
}

export interface SessionSnapshotItem {
  id: string
  scan_run_id: string
  server_id: string
  captured_at: string
  database_name: string
  login_name: string
  client_host: string
  client_ip: string
  app_name: string
  session_count: number
}

export interface PrincipalAccessDetail {
  account: AccessAccountSummary
  inherited_roles: PrincipalRecord[]
  member_principals: PrincipalRecord[]
  database_access: PrincipalDatabaseAccess[]
  routines: PrincipalRoutineAccess[]
  objects: PrincipalObjectAccess[]
  sessions: SessionSnapshotItem[]
}

export type UnsubscribeFn = () => void

export interface ActivityStat {
  id: string
  server_id: string
  kind: 'routine' | 'job' | string
  database_name: string
  schema_name: string
  name: string
  enabled: boolean
  run_count: number
  fail_count: number
  window_seconds: number
  last_run_at: string
  last_status: string
  last_failed_at: string
  last_error: string
  captured_at: string
}

export interface ObjectUsageStat {
  id: string
  server_id: string
  scope: 'database' | 'table' | string
  database_name: string
  schema_name: string
  object_name: string
  last_read_at: string
  last_write_at: string
  read_ops: number
  write_ops: number
  ddl_modified_at: string
  created_at: string
  stats_since: string
  captured_at: string
  last_observed_activity_at?: string
  first_observed_at?: string
}

export interface ServerActivity {
  stats: ActivityStat[]
  routine_captured_at: string
  job_captured_at: string
  // "code" or "code|parameter": why a kind could not be read, or what is missing from it.
  routine_notes?: string[] | null
  job_notes?: string[] | null
  database_usage?: ObjectUsageStat[] | null
  table_usage?: ObjectUsageStat[] | null
  usage_captured_at?: string
  usage_notes?: string[] | null
  server_started_at?: string
  database_activity?: Record<string, DatabaseActivitySummary>
}

export interface MatchDatabasesRequest {
  raw_terms: string
  server_id?: string
}

export interface DatabaseTermMatch {
  term: string
  kind: 'table' | 'view' | 'synonym' | 'column' | 'routine' | string
  match_type: 'exact' | 'partial' | string
  object_id?: string
  routine_id?: string
  schema_name?: string
  object_name?: string
  column_name?: string
  data_type?: string
  is_nullable?: boolean
  is_pk?: boolean
  default_expr?: string
  check_or_enum_values?: string
}

export interface DatabaseMatchCandidate {
  server_id: string
  server_name: string
  engine: string
  database_id: string
  database_name: string
  matched_terms_count: number
  total_terms_count: number
  exact_match_count: number
  score: number
  coverage_pct: number
  matches: DatabaseTermMatch[]
  missing_terms: string[]
  usage?: ObjectUsageStat | null
}

export interface MatchDatabasesResult {
  terms: string[]
  candidates: DatabaseMatchCandidate[]
  terms_truncated?: boolean
  total_terms_input?: number
  max_terms?: number
  candidates_truncated?: boolean
  total_candidates?: number
  max_candidates?: number
}

export interface LineageJob {
  name: string
  step_name: string
  via: string
  activity: ActivityStat | null
}

export interface LineageRoutine {
  routine_id: string
  database_id: string
  database_name: string
  schema_name: string
  name: string
  routine_type: string
  reads: string[]
  writes: string[]
  external: string[]
  calls?: string[]
  called_by: string[]
  triggered_by?: string
  trigger_event?: string
  has_dynamic_sql?: boolean
  jobs: LineageJob[]
  activity: ActivityStat | null
}

export interface ObjectLineage {
  object_id: string
  database_name: string
  schema_name: string
  name: string
  writers: LineageRoutine[]
  readers: LineageRoutine[]
  triggers?: LineageRoutine[]
  routine_stats_captured: boolean
  job_stats_captured: boolean
}

export type CascadeDirection = 'downstream' | 'upstream' | 'both'
export type CascadeEdgeKind = 'triggers' | 'calls' | 'writes' | 'reads'

export interface CascadeRequest {
  root_kind: 'object' | 'routine' | string
  root_id: string
  direction?: CascadeDirection | string
  max_depth?: number
  writes_only?: boolean
  max_nodes?: number
}

export interface CascadeNode {
  id: string
  kind: 'object' | 'routine' | 'external' | string
  entity_id: string
  database_id: string
  database_name: string
  schema_name: string
  name: string
  sub_type: string
  depth: number
  direction: 'root' | 'downstream' | 'upstream' | string
  cross_db: boolean
  has_dynamic_sql?: boolean
  is_encrypted?: boolean
  trigger_event?: string
  activity?: ActivityStat | null
  applications?: ApplicationRef[]
}

export interface CascadeImpactedApp {
  id: string
  name: string
  kind: string
  environment?: string
  criticality: string
  match_scope: 'direct' | 'database' | 'server' | string
  matched_nodes: string[]
}

export interface CascadeEdge {
  id: string
  source: string
  target: string
  edge_kind: CascadeEdgeKind | string
  label: string
  cross_db: boolean
  is_cycle?: boolean
}

export interface CascadeSummary {
  total_nodes: number
  total_edges: number
  max_depth_reached: number
  tables_affected: number
  triggers_hit: number
  routines_hit: number
  cross_db_hops: number
  cycles_detected: number
  dynamic_sql_count: number
  encrypted_count: number
  impacted_apps_count?: number
  truncated: boolean
}

export interface CascadeResult {
  root_id: string
  root_kind: string
  server_id: string
  server_name: string
  engine: string
  direction: string
  max_depth: number
  writes_only: boolean
  nodes: CascadeNode[]
  edges: CascadeEdge[]
  impacted_apps?: CascadeImpactedApp[]
  summary: CascadeSummary
  truncated_reason?: string
}

export type BaselineCategory = 'manual' | 'pre_deploy' | 'post_deploy' | 'audit' | 'migration'

export interface BaselineColumn {
  ordinal_pos: number
  name: string
  data_type: string
  is_nullable: boolean
  is_pk: boolean
  default_expr?: string
  description?: string
  check_or_enum_values?: string
}

export interface BaselineObject {
  schema_name: string
  name: string
  object_type: string
  parent_schema?: string
  parent_name?: string
  row_estimate: number
  description?: string
  is_encrypted?: boolean
  content_hash?: string
  columns: BaselineColumn[]
}

export interface BaselineForeignKey {
  constraint_name: string
  src_schema: string
  src_table: string
  src_column: string
  dst_schema: string
  dst_table: string
  dst_column: string
}

export interface BaselineRoutine {
  schema_name: string
  name: string
  routine_type: string
  signature?: string
  description?: string
  definition?: string
  is_encrypted?: boolean
  content_hash?: string
}

export interface BaselinePermission {
  principal_name: string
  principal_type: string
  is_superuser_or_sysadmin?: boolean
  is_disabled?: boolean
  scope_type: string
  object_name?: string
  permission_name: string
  state: string
}

export interface BaselineRoleMembership {
  member_name: string
  role_name: string
  scope: string
}

export interface BaselineAnnotation {
  target_kind: string
  target_key: string
  relative_key: string
  notes: string
  source: string
  updated_at?: string
}

export interface BaselinePayload {
  schema_version: number
  captured_at: string
  server_name: string
  engine: EngineKind | string
  engine_version?: string
  database_name: string
  owner?: string
  collation?: string
  size_mb: number
  objects: BaselineObject[]
  foreign_keys: BaselineForeignKey[]
  routines: BaselineRoutine[]
  permissions: BaselinePermission[]
  role_memberships: BaselineRoleMembership[]
  annotations: BaselineAnnotation[]
}

export interface BaselineSummary {
  tables: number
  views: number
  columns: number
  foreign_keys: number
  routines: number
  permissions: number
  role_memberships: number
  annotations: number
  uncompressed_bytes: number
}

export interface BaselineRecord {
  id: string
  server_id: string
  database_id: string
  server_name: string
  engine: EngineKind | string
  database_name: string
  label: string
  category: BaselineCategory | string
  notes: string
  created_at: string
  schema_hash: string
  content_hash: string
  payload_bytes: number
  summary: BaselineSummary
}

export interface BaselineDetail {
  baseline: BaselineRecord
  payload: BaselinePayload
}

export interface CreateBaselineRequest {
  server_id: string
  database_id: string
  label: string
  category: BaselineCategory | string
  notes: string
  include_annotations: boolean
}

export interface BaselineFilter {
  server_id?: string
  database_id?: string
  database_name?: string
  category?: string
  search?: string
  created_from?: string
  created_to?: string
  limit?: number
  offset?: number
}

export interface UpdateBaselineMetaRequest {
  id: string
  label: string
  category: BaselineCategory | string
  notes: string
}

export type DiffSideKind = 'baseline' | 'current_db'
export type DiffChangeKind = 'added' | 'removed' | 'modified'
export type DiffSeverity = 'breaking' | 'warning' | 'info'

export interface DiffSideRef {
  kind: DiffSideKind | string
  id: string
  label: string
  server_name: string
  engine: EngineKind | string
  database_name: string
  captured_at: string
  schema_hash: string
  category?: string
}

export interface DiffOptions {
  ignore_schema: boolean
  ignore_whitespace: boolean
  ignore_comments: boolean
  normalize_self_db_name: boolean
  include_permissions: boolean
}

export interface ColumnDiff {
  column_name: string
  change: DiffChangeKind | string
  severity: DiffSeverity | string
  reasons: string[]
  before?: BaselineColumn
  after?: BaselineColumn
}

export interface ObjectDiff {
  key: string
  schema_name: string
  name: string
  object_type: string
  before_schema?: string
  after_schema?: string
  change: DiffChangeKind | string
  severity: DiffSeverity | string
  reasons: string[]
  column_diffs: ColumnDiff[]
  before_col_count: number
  after_col_count: number
}

export interface ForeignKeyDiff {
  key: string
  constraint_name: string
  src_table: string
  src_column: string
  dst_table: string
  dst_column: string
  change: DiffChangeKind | string
  severity: DiffSeverity | string
  before?: BaselineForeignKey
  after?: BaselineForeignKey
}

export interface DiffLine {
  kind: 'context' | 'add' | 'remove' | string
  old_line: number
  new_line: number
  text: string
}

export interface RoutineDiff {
  key: string
  schema_name: string
  name: string
  routine_type: string
  before_schema?: string
  after_schema?: string
  change: DiffChangeKind | string
  severity: DiffSeverity | string
  reasons: string[]
  signature_before?: string
  signature_after?: string
  added_lines: number
  removed_lines: number
  diff_truncated?: boolean
  hunks: DiffLine[]
}

export interface PermissionDiff {
  principal_name: string
  principal_type: string
  scope_type: string
  object_name: string
  permission_name: string
  state_before?: string
  state_after?: string
  change: DiffChangeKind | string
  severity: DiffSeverity | string
}

export interface RoleMembershipDiff {
  member_name: string
  role_name: string
  scope: string
  change: DiffChangeKind | string
  severity: DiffSeverity | string
}

export interface BaselineDiffSummary {
  total_changes: number
  breaking_count: number
  warning_count: number
  info_count: number
  objects_added: number
  objects_removed: number
  objects_modified: number
  objects_unchanged: number
  columns_added: number
  columns_removed: number
  columns_modified: number
  foreign_keys_added: number
  foreign_keys_removed: number
  routines_added: number
  routines_removed: number
  routines_modified: number
  routines_unchanged: number
  permissions_added: number
  permissions_removed: number
  permissions_modified: number
  memberships_added: number
  memberships_removed: number
  same_schema_hash: boolean
  cross_database: boolean
  cross_engine: boolean
}

export interface ImpactedApplication {
  id: string
  name: string
  kind: string
  environment?: string
  criticality: string
  lifecycle?: string
  owner?: string
  match_scope: 'direct' | 'database' | 'server' | string
  matched_assets: string[]
  breaking_hits: number
  warning_hits: number
  info_hits: number
}

export interface DiffReport {
  left: DiffSideRef
  right: DiffSideRef
  options: DiffOptions
  generated_at: string
  summary: BaselineDiffSummary
  impacted_apps?: ImpactedApplication[]
  objects: ObjectDiff[]
  foreign_keys: ForeignKeyDiff[]
  routines: RoutineDiff[]
  permissions: PermissionDiff[]
  role_memberships: RoleMembershipDiff[]
  notes: string[]
}

export interface CompareBaselinesRequest {
  left_kind: DiffSideKind | string
  left_id: string
  right_kind: DiffSideKind | string
  right_id: string
  options: DiffOptions
}

export type DiffExportFormat = 'markdown' | 'json' | 'html' | 'ai_markdown'

export interface FormatDiffReportRequest extends CompareBaselinesRequest {
  format: DiffExportFormat | string
  redact_hosts: boolean
}

export type ApplicationKind =
  | 'application'
  | 'platform'
  | 'service'
  | 'integration'
  | 'reporting'
  | 'other'

export type ApplicationEnvironment =
  | ''
  | 'production'
  | 'staging'
  | 'development'
  | 'legacy'
  | 'shared'

export type ApplicationCriticality = 'critical' | 'high' | 'medium' | 'low'

export type ApplicationLifecycle =
  | 'active'
  | 'maintenance'
  | 'deprecated'
  | 'decommissioned'
  | 'planned'

export type ApplicationAssetKind =
  | 'server'
  | 'database'
  | 'object'
  | 'routine'
  | 'principal'
  | 'external'

export type ApplicationUsageRole =
  | 'uses'
  | 'read'
  | 'write'
  | 'read_write'
  | 'execute'
  | 'owner'
  | 'auth'

export interface ApplicationRecord {
  id: string
  name: string
  slug: string
  kind: ApplicationKind | string
  environment: ApplicationEnvironment | string
  criticality: ApplicationCriticality | string
  lifecycle: ApplicationLifecycle | string
  owner: string
  repo_url: string
  tags: string[]
  notes: string
  asset_count: number
  created_at: string
  updated_at: string
}

export interface ApplicationAssetRecord {
  id: string
  application_id: string
  asset_kind: ApplicationAssetKind | string
  asset_key: string
  display_name: string
  usage_role: ApplicationUsageRole | string
  notes: string
  created_at: string
  updated_at: string
}

export interface ApplicationFilter {
  kind?: string
  environment?: string
  criticality?: string
  lifecycle?: string
  tag?: string
  search?: string
}

export interface SaveApplicationRequest {
  id?: string
  name: string
  kind: string
  environment: string
  criticality: string
  lifecycle: string
  owner: string
  repo_url: string
  tags: string[]
  notes: string
}

export interface ApplicationAssetInput {
  asset_kind: string
  asset_key: string
  display_name: string
  usage_role: string
  notes: string
}

export interface SaveApplicationAssetsRequest {
  application_id: string
  items: ApplicationAssetInput[]
  create_only?: boolean
}

export interface ApplicationRef {
  id: string
  name: string
  criticality: string
  usage_role?: string
}

export interface AssetApplicationLink {
  application_id: string
  application_name: string
  criticality: string
  asset_kind: string
  asset_key: string
  usage_role: string
  database_id?: string
  target_id?: string
}

export interface MigrateAppLabelsResult {
  found_bookmarks: number
  created_apps: number
  linked_assets: number
  cleaned_bookmarks: number
  skipped_bookmarks: number
  skipped_details?: string[]
}

export interface ResolvedApplicationAsset extends ApplicationAssetRecord {
  resolved: boolean
  server_id?: string
  server_name?: string
  engine?: string
  database_id?: string
  database_name?: string
  object_id?: string
  object_type?: string
  routine_id?: string
  routine_type?: string
  principal_id?: string
  principal_type?: string
  size_mb?: number
  shared_with_apps: ApplicationRef[]
}

export interface ApplicationFootprintSummary {
  total_assets: number
  server_count: number
  database_count: number
  object_count: number
  routine_count: number
  principal_count: number
  external_count: number
  unresolved_count: number
  shared_asset_count: number
  estimated_size_mb?: number
}

export interface ApplicationDetailView {
  application: ApplicationRecord
  assets: ResolvedApplicationAsset[]
  summary: ApplicationFootprintSummary
}

export interface ApplicationAssetSuggestion {
  asset_kind: ApplicationAssetKind | string
  asset_key: string
  display_name: string
  server_name?: string
  database_name?: string
  suggested_role: ApplicationUsageRole | string
  confidence: 'high' | 'medium' | string
  reason_code: 'annotation_match' | 'custody_match' | 'session_app_match' | 'name_match' | string
  reason_detail: string
}

export interface SharedAssetEntry {
  asset_kind: ApplicationAssetKind | string
  asset_key: string
  display_name: string
  server_name?: string
  database_name?: string
  resolved: boolean
  applications: ApplicationRef[]
}

export interface UnmappedDatabaseEntry {
  server_id: string
  server_name: string
  engine: string
  database_id: string
  database_name: string
  asset_key: string
  size_mb?: number
}

export interface ApplicationCoverageReport {
  total_applications: number
  total_mapped_assets: number
  shared_assets_count: number
  total_user_databases: number
  covered_user_databases: number
  uncovered_user_databases: number
  by_kind: Record<string, number>
  by_environment: Record<string, number>
  by_criticality: Record<string, number>
  by_lifecycle: Record<string, number>
  shared_assets: SharedAssetEntry[]
  unmapped_databases: UnmappedDatabaseEntry[]
}

export type ReportTemplate = 'inventory' | 'migration' | 'cleanup' | 'custom'
export type ReportScopeMode = 'all' | 'servers' | 'databases' | 'application' | 'bookmark_group'
export type ReportFormat = 'html' | 'csv' | 'markdown'
export type ReportCSVTarget =
  | 'inventory'
  | 'top_tables'
  | 'cleanup'
  | 'blockers'
  | 'dependencies'
  | 'accounts'
  | 'access_risks'
  | 'failing_jobs'

export interface ReportScope {
  mode: ReportScopeMode | string
  server_ids: string[]
  database_ids: string[]
  application_id: string
  bookmark_group: string
  operational_statuses: string[]
  only_unmapped: boolean
  only_favorites: boolean
  include_system_dbs: boolean
  include_not_visible: boolean
  min_inactive_days?: number
}

export interface ReportCleanupCriteria {
  include_low_status: boolean
  include_idle: boolean
  idle_days: number
  include_unmapped: boolean
  include_not_visible: boolean
  include_high_space: boolean
  min_reclaim_mb: number
}

export interface ReportSections {
  executive_kpis: boolean
  kpi_items?: string[]
  database_inventory: boolean
  inventory_columns: string[]
  top_tables: boolean
  top_tables_columns?: string[]
  top_tables_limit: number
  min_table_size_mb: number
  migration_blockers: boolean
  cross_dependencies: boolean
  access_accounts: boolean
  access_risks?: boolean
  failing_jobs?: boolean
  cleanup_candidates: boolean
  cleanup_criteria?: ReportCleanupCriteria
}

export interface ReportBranding {
  include_logo: boolean
  title: string
  subtitle: string
  locale: string
  format: ReportFormat | string
  csv_target: ReportCSVTarget | string
  redact_hosts: boolean
  hide_glossary?: boolean
}

export interface ReportRequest {
  template: ReportTemplate | string
  scope: ReportScope
  sections: ReportSections
  branding: ReportBranding
}

export interface CatalogServerOption {
  id: string
  name: string
  host?: string
  port?: number
  instance_name?: string
  engine: string
  database_count: number
  total_size_mb: number
  unmeasured_db_count?: number
}

export interface CatalogDatabaseOption {
  id: string
  server_id: string
  server_name: string
  server_host?: string
  engine: string
  name: string
  state: string
  operational_status: string
  size_mb: number
  size_measured?: boolean
  has_app: boolean
  app_names: string
  is_favorite: boolean
  is_system: boolean
}

export interface CatalogAppOption {
  id: string
  name: string
  criticality: string
  asset_count: number
}

export interface ReportCatalogMeta {
  servers: CatalogServerOption[]
  databases: CatalogDatabaseOption[]
  applications: CatalogAppOption[]
  bookmark_groups: string[]
  workspace_name: string
  enforce_host_redaction: boolean
}

export interface ReportSummary {
  servers_count: number
  databases_count: number
  tables_count: number
  total_size_mb: number
  unmeasured_size_db_count?: number
  data_mb: number
  index_mb: number
  log_mb: number
  free_mb: number
  identified_db_count: number
  identified_size_mb: number
  unmapped_db_count: number
  unmapped_size_mb: number
  cleanup_candidate_count: number
  cleanup_candidate_mb: number
  reclaimable_free_and_log_mb: number
  blocker_count: number
  idle_db_count?: number
  access_risk_count?: number
  failing_job_count?: number
  redacted: boolean
  policy_forced_redaction: boolean
  incomplete_data?: boolean
  warnings?: string[]
  generated_at: string
}

export interface ReportDatabaseRow {
  server_id: string
  server_name: string
  server_host?: string
  server_port?: number
  server_instance?: string
  engine: string
  engine_version: string
  database_id: string
  database_name: string
  state: string
  operational_status: string
  applications: string
  owner: string
  description: string
  size_mb: number
  size_measured?: boolean
  data_mb: number
  index_mb: number
  log_mb: number
  free_mb: number
  objects_count: number
  views_count: number
  routines_count: number
  read_ops: number
  write_ops: number
  last_activity_at: string
  activity_verdict?: string
  days_since_activity?: number
  observation_since?: string
  restarted_after_last_use?: boolean
  inbound_refs?: number
  active_sessions: number
  last_scanned_at: string
  is_favorite: boolean
}

export interface ReportTableRow {
  server_name: string
  database_name: string
  schema_name: string
  object_name: string
  object_type: string
  row_estimate: number
  total_mb: number
  data_mb: number
  index_mb: number
  lob_mb: number
  free_mb: number
  heavy_columns: number
  heavy_col_names: string
  max_pg_col_est_mb: number
}

export interface ReportBlockerRow {
  severity: string
  category: string
  server_name: string
  database_name: string
  item_name: string
  detail: string
  size_mb: number
}

export interface ReportDependencyRow {
  kind: string
  source_server: string
  source_db: string
  source_item: string
  target_server: string
  target_db: string
  target_detail: string
}

export interface ReportAccountRow {
  server_name: string
  database_name: string
  principal_name: string
  principal_type: string
  is_privileged: boolean
  is_disabled: boolean
  grant_count: number
  deny_count: number
  custodian: string
}

export interface ReportAccessRiskRow {
  severity: string
  risk_code: string
  server_name: string
  database_name: string
  principal_name: string
  principal_type: string
  detail: string
  grant_count: number
  deny_count: number
  custodian: string
}

export interface ReportFailingJobRow {
  server_name: string
  job_name: string
  enabled: boolean
  run_count: number
  fail_count: number
  fail_rate_pct: number
  last_run_at: string
  last_failed_at: string
  last_status: string
  last_error: string
}

export interface ReportPresetRecord {
  id: string
  name: string
  description: string
  config_json: string
  created_at: string
  updated_at: string
}

export interface SaveReportPresetRequest {
  id?: string
  name: string
  description?: string
  config: ReportRequest
}

export interface ReportCleanupRow {
  server_name: string
  database_name: string
  status: string
  reason: string
  inbound_refs: number
  size_mb: number
  size_measured?: boolean
  free_mb: number
  excess_log_mb: number
  reclaimable_mb: number
  applications: string
  activity_verdict?: string
  last_activity_at?: string
  days_since_activity?: number
  observation_since?: string
  restarted_after_last_use?: boolean
}

export interface ReportData {
  databases: ReportDatabaseRow[]
  top_tables: ReportTableRow[]
  blockers: ReportBlockerRow[]
  dependencies: ReportDependencyRow[]
  accounts: ReportAccountRow[]
  access_risks?: ReportAccessRiskRow[]
  failing_jobs?: ReportFailingJobRow[]
  cleanup: ReportCleanupRow[]
  total_databases: number
  total_top_tables: number
  total_blockers: number
  total_dependencies: number
  total_accounts: number
  total_access_risks?: number
  total_failing_jobs?: number
  total_cleanup: number
}

export interface ReportPreview {
  summary: ReportSummary
  data: ReportData
  scope_label: string
  preview_limit: number
}

export interface GeneratedReport {
  format: ReportFormat | string
  content: string
  suggested_filename: string
  byte_size: number
  summary: ReportSummary
}
