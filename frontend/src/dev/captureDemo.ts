import { createFallbackMockApi } from '../types/mockApi'
import { buildMockLogbookOverview, searchMockLogbook } from '../types/mockLogbook'
import { setApiOverride, type TejonApi } from '../types/api'
import type {
  AccessAccountSummary,
  AccessGovernanceReport,
  AnnotationRecord,
  ApplicationAssetSuggestion,
  ApplicationCoverageReport,
  ApplicationDetailView,
  ApplicationRecord,
  AppStatus,
  BaselineDetail,
  BaselineFilter,
  BaselineRecord,
  CatalogBookmarkRecord,
  CatalogDependencyRecord,
  ColumnRecord,
  ContextPresetRecord,
  DBObjectRecord,
  DatabaseRecord,
  DiffReport,
  ForeignKeyRecord,
  GraphEdge,
  GraphNode,
  ObjectDetail,
  PermissionRecord,
  PrincipalAccessDetail,
  PrincipalRecord,
  RoutineRecord,
  SavedQueryRecord,
  SecurityAuditRecord,
  ServerView,
  UpdateCheckResult,
  WorkspaceInfo,
} from '../types/models'
import { useAppStore, type NavTab } from '../stores/app'
import { useContextBasketStore } from '../stores/contextBasket'

const NOW = '2026-12-07T14:20:00Z'

const DEMO_SERVERS: ServerView[] = [
  {
    id: 'srv-erp-sql',
    name: 'ERP-PROD-SQL',
    engine: 'mssql',
    engine_version: 'Microsoft SQL Server 2022 (RTM-CU14)',
    engine_major_version: 16,
    engine_edition: 'Enterprise Edition',
    host: 'sql-erp-01.corp.local',
    port: 1433,
    instance_name: 'ERPMAIN',
    default_db: 'ContabilidadDB',
    auth_mode: 'sql',
    username: 'tejonmap_ro',
    tls_mode: 'strict',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    ro_override_mode: '',
    ro_override_expires_at: '',
    ro_override_reason: '',
    ro_override_ticket: '',
    ro_override_actor: '',
    ro_override_accepted_at: '',
    ro_override_audit_codes: [],
    ro_override_expired: false,
    last_audit_status: 'green',
    last_audit_json: JSON.stringify({
      status: 'green',
      engine_version: 'Microsoft SQL Server 2022 (RTM-CU14)',
      engine_major_version: 16,
      engine_edition: 'Enterprise Edition',
      issues: [],
      warnings: [],
      recommended_ro_script: 'GRANT VIEW ANY DEFINITION TO [tejonmap_ro];',
    }),
    last_scanned_at: NOW,
    database_count: 2,
    scanning: false,
  },
  {
    id: 'srv-fin-pg',
    name: 'FINANZAS-PG16',
    engine: 'postgres',
    engine_version: 'PostgreSQL 16.4',
    engine_major_version: 16,
    engine_edition: 'Community',
    host: 'pg-finanzas.corp.local',
    port: 5432,
    instance_name: '',
    default_db: 'FinanzasCore',
    auth_mode: 'sql',
    username: 'tejonmap_ro',
    tls_mode: 'strict',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    ro_override_mode: '',
    ro_override_expires_at: '',
    ro_override_reason: '',
    ro_override_ticket: '',
    ro_override_actor: '',
    ro_override_accepted_at: '',
    ro_override_audit_codes: [],
    ro_override_expired: false,
    last_audit_status: 'green',
    last_audit_json: JSON.stringify({
      status: 'green',
      engine_version: 'PostgreSQL 16.4',
      engine_major_version: 16,
      engine_edition: 'Community',
      issues: [],
      warnings: [],
      recommended_ro_script: 'GRANT pg_read_all_stats TO tejonmap_ro;',
    }),
    last_scanned_at: NOW,
    database_count: 1,
    scanning: false,
  },
  {
    id: 'srv-ecom-mysql',
    name: 'ECOMMERCE-MY8',
    engine: 'mysql',
    engine_version: 'MySQL 8.4.3 LTS',
    engine_major_version: 8,
    engine_edition: 'Community',
    host: 'mysql-ecom-01.corp.local',
    port: 3306,
    instance_name: '',
    default_db: 'TiendaOnlineDB',
    auth_mode: 'sql',
    username: 'tejonmap_ro',
    tls_mode: 'strict',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    ro_override_mode: '',
    ro_override_expires_at: '',
    ro_override_reason: '',
    ro_override_ticket: '',
    ro_override_actor: '',
    ro_override_accepted_at: '',
    ro_override_audit_codes: [],
    ro_override_expired: false,
    last_audit_status: 'green',
    last_audit_json: JSON.stringify({
      status: 'green',
      engine_version: 'MySQL 8.4.3 LTS',
      engine_major_version: 8,
      engine_edition: 'Community',
      issues: [],
      warnings: [],
      recommended_ro_script: "GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';",
    }),
    last_scanned_at: NOW,
    database_count: 1,
    scanning: false,
  },
  {
    id: 'srv-log-maria',
    name: 'LOGISTICA-MARIADB',
    engine: 'mariadb',
    engine_version: 'MariaDB 11.4.4',
    engine_major_version: 11,
    engine_edition: 'Community',
    host: 'maria-logistica.corp.local',
    port: 3306,
    instance_name: '',
    default_db: 'DespachosDB',
    auth_mode: 'sql',
    username: 'tejonmap_ro',
    tls_mode: 'strict',
    trust_server_cert: false,
    save_password: true,
    has_saved_password: true,
    ro_override_allowed: false,
    ro_override_mode: '',
    ro_override_expires_at: '',
    ro_override_reason: '',
    ro_override_ticket: '',
    ro_override_actor: '',
    ro_override_accepted_at: '',
    ro_override_audit_codes: [],
    ro_override_expired: false,
    last_audit_status: 'green',
    last_audit_json: JSON.stringify({
      status: 'green',
      engine_version: 'MariaDB 11.4.4',
      engine_major_version: 11,
      engine_edition: 'Community',
      issues: [],
      warnings: [],
      recommended_ro_script: "GRANT SELECT, SHOW VIEW, PROCESS ON *.* TO 'tejonmap_ro'@'%';",
    }),
    last_scanned_at: NOW,
    database_count: 1,
    scanning: false,
  },
  {
    id: 'srv-legacy-sql',
    name: 'LEGACY-2012',
    engine: 'mssql',
    engine_version: 'Microsoft SQL Server 2012 (SP4)',
    engine_major_version: 11,
    engine_edition: 'Standard Edition',
    host: 'sql-legacy-02.corp.local',
    port: 1433,
    instance_name: '',
    default_db: 'ArchivoERP',
    auth_mode: 'sql',
    username: 'svc_auditoria_ro',
    tls_mode: 'true',
    trust_server_cert: true,
    save_password: false,
    has_saved_password: false,
    ro_override_allowed: true,
    ro_override_mode: 'timed_24h',
    ro_override_expires_at: '2026-12-08T14:20:00Z',
    ro_override_reason: 'Ventana de inventario contable anual con cuenta heredada.',
    ro_override_ticket: 'CHG-2026-0418',
    ro_override_actor: 'mscott@corp.local',
    ro_override_accepted_at: NOW,
    ro_override_audit_codes: ['DB_WRITER_INHERITED'],
    ro_override_expired: false,
    last_audit_status: 'amber',
    last_audit_json: JSON.stringify({
      status: 'amber',
      engine_version: 'Microsoft SQL Server 2012 (SP4)',
      engine_major_version: 11,
      engine_edition: 'Standard Edition',
      issues: [
        {
          code: 'DB_WRITER_INHERITED',
          severity: 'amber',
          message: 'Permiso elevado heredado en base ArchivoERP',
          detail: 'La cuenta pertenece a un rol heredado con permisos amplios; use override auditable o cuenta RO dedicada.',
        },
      ],
      warnings: ['Motor heredado SQL Server 2012: algunas DMV avanzadas no están disponibles.'],
      recommended_ro_script: 'CREATE LOGIN [tejonmap_ro] WITH PASSWORD = \'...\';\nGRANT VIEW ANY DEFINITION TO [tejonmap_ro];',
    }),
    last_scanned_at: NOW,
    database_count: 1,
    scanning: false,
  },
]

const DEMO_DATABASES: DatabaseRecord[] = [
  {
    id: 'db-contabilidad',
    server_id: 'srv-erp-sql',
    name: 'ContabilidadDB',
    state: 'ONLINE',
    accessible: true,
    owner: 'dbo',
    collation: 'Modern_Spanish_CI_AS',
    size_mb: 14820,
    metadata_json: '{}',
    last_seen_at: NOW,
  },
  {
    id: 'db-ventas',
    server_id: 'srv-erp-sql',
    name: 'VentasDB',
    state: 'ONLINE',
    accessible: true,
    owner: 'dbo',
    collation: 'Modern_Spanish_CI_AS',
    size_mb: 8940,
    metadata_json: '{}',
    last_seen_at: NOW,
  },
  {
    id: 'db-finanzas',
    server_id: 'srv-fin-pg',
    name: 'FinanzasCore',
    state: 'ONLINE',
    accessible: true,
    owner: 'postgres',
    collation: 'es_CL.UTF-8',
    size_mb: 6120,
    metadata_json: '{}',
    last_seen_at: NOW,
  },
  {
    id: 'db-archivo',
    server_id: 'srv-legacy-sql',
    name: 'ArchivoERP',
    state: 'ONLINE',
    accessible: true,
    owner: 'dbo',
    collation: 'SQL_Latin1_General_CP1_CI_AS',
    size_mb: 22400,
    metadata_json: '{}',
    last_seen_at: NOW,
  },
  {
    id: 'db-tienda',
    server_id: 'srv-ecom-mysql',
    name: 'TiendaOnlineDB',
    state: 'ONLINE',
    accessible: true,
    owner: 'mysql',
    collation: 'utf8mb4_0900_ai_ci',
    size_mb: 9340,
    metadata_json: '{}',
    last_seen_at: NOW,
  },
  {
    id: 'db-despachos',
    server_id: 'srv-log-maria',
    name: 'DespachosDB',
    state: 'ONLINE',
    accessible: true,
    owner: 'mariadb',
    collation: 'utf8mb4_unicode_ci',
    size_mb: 4280,
    metadata_json: '{}',
    last_seen_at: NOW,
  },
]

const DEMO_OBJECTS: DBObjectRecord[] = [
  {
    id: 'obj-facturas',
    database_id: 'db-contabilidad',
    schema_name: 'dbo',
    name: 'Facturas',
    object_type: 'TABLE',
    parent_object_id: '',
    row_estimate: 1425800,
    description: 'Cabecera de facturas tributarias emitidas y conciliadas.',
    is_encrypted: false,
    metadata_json: '{}',
    content_hash: 'h-facturas',
    last_seen_at: NOW,
  },
  {
    id: 'obj-clientes',
    database_id: 'db-contabilidad',
    schema_name: 'dbo',
    name: 'Clientes',
    object_type: 'TABLE',
    parent_object_id: '',
    row_estimate: 48200,
    description: 'Maestro de clientes activos con segmento tributario.',
    is_encrypted: false,
    metadata_json: '{}',
    content_hash: 'h-clientes',
    last_seen_at: NOW,
  },
  {
    id: 'obj-asientos',
    database_id: 'db-contabilidad',
    schema_name: 'dbo',
    name: 'AsientosContables',
    object_type: 'TABLE',
    parent_object_id: '',
    row_estimate: 6810400,
    description: 'Libro diario contable por centro de costo y periodo.',
    is_encrypted: false,
    metadata_json: '{}',
    content_hash: 'h-asientos',
    last_seen_at: NOW,
  },
  {
    id: 'obj-vw-resumen',
    database_id: 'db-contabilidad',
    schema_name: 'dbo',
    name: 'vw_ResumenMensual',
    object_type: 'VIEW',
    parent_object_id: '',
    row_estimate: 1850,
    description: 'Vista consolidada de facturación mensual por unidad.',
    is_encrypted: false,
    metadata_json: '{}',
    content_hash: 'h-vw-resumen',
    last_seen_at: NOW,
  },
  {
    id: 'obj-pedidos',
    database_id: 'db-ventas',
    schema_name: 'dbo',
    name: 'Pedidos',
    object_type: 'TABLE',
    parent_object_id: '',
    row_estimate: 920300,
    description: 'Órdenes comerciales origen de facturación.',
    is_encrypted: false,
    metadata_json: '{}',
    content_hash: 'h-pedidos',
    last_seen_at: NOW,
  },
  {
    id: 'obj-pagos',
    database_id: 'db-finanzas',
    schema_name: 'finance',
    name: 'pagos_conciliados',
    object_type: 'TABLE',
    parent_object_id: '',
    row_estimate: 1185000,
    description: 'Pagos bancarios conciliados vía FDW desde ERP.',
    is_encrypted: false,
    metadata_json: '{}',
    content_hash: 'h-pagos',
    last_seen_at: NOW,
  },
]

const DEMO_COLUMNS: Record<string, ColumnRecord[]> = {
  'obj-facturas': [
    { id: 'c-f-1', object_id: 'obj-facturas', ordinal_pos: 1, name: 'FacturaID', data_type: 'bigint', is_nullable: false, is_pk: true, default_expr: '', description: 'Identificador interno de factura', check_or_enum_values: '' },
    { id: 'c-f-2', object_id: 'obj-facturas', ordinal_pos: 2, name: 'ClienteID', data_type: 'int', is_nullable: false, is_pk: false, default_expr: '', description: 'Referencia al maestro dbo.Clientes', check_or_enum_values: '' },
    { id: 'c-f-3', object_id: 'obj-facturas', ordinal_pos: 3, name: 'FolioSII', data_type: 'varchar(32)', is_nullable: false, is_pk: false, default_expr: '', description: 'Folio electrónico oficial', check_or_enum_values: '' },
    { id: 'c-f-4', object_id: 'obj-facturas', ordinal_pos: 4, name: 'FechaEmision', data_type: 'date', is_nullable: false, is_pk: false, default_expr: 'GETDATE()', description: 'Fecha contable de emisión', check_or_enum_values: '' },
    { id: 'c-f-5', object_id: 'obj-facturas', ordinal_pos: 5, name: 'MontoTotal', data_type: 'decimal(18,2)', is_nullable: false, is_pk: false, default_expr: '0', description: 'Monto bruto en moneda base', check_or_enum_values: '' },
    { id: 'c-f-6', object_id: 'obj-facturas', ordinal_pos: 6, name: 'Estado', data_type: 'varchar(20)', is_nullable: false, is_pk: false, default_expr: "'EMITIDA'", description: 'Ciclo de vida de conciliación', check_or_enum_values: 'EMITIDA|CONCILIADA|ANULADA' },
  ],
  'obj-clientes': [
    { id: 'c-c-1', object_id: 'obj-clientes', ordinal_pos: 1, name: 'ClienteID', data_type: 'int', is_nullable: false, is_pk: true, default_expr: '', description: 'PK cliente', check_or_enum_values: '' },
    { id: 'c-c-2', object_id: 'obj-clientes', ordinal_pos: 2, name: 'RazonSocial', data_type: 'nvarchar(180)', is_nullable: false, is_pk: false, default_expr: '', description: 'Nombre legal', check_or_enum_values: '' },
    { id: 'c-c-3', object_id: 'obj-clientes', ordinal_pos: 3, name: 'Segmento', data_type: 'varchar(30)', is_nullable: false, is_pk: false, default_expr: "'PYME'", description: 'Clasificación comercial', check_or_enum_values: 'ENTERPRISE|PYME|PUBLICO' },
  ],
}

const DEMO_FKS: ForeignKeyRecord[] = [
  {
    id: 'fk-fact-cli',
    database_id: 'db-contabilidad',
    constraint_name: 'FK_Facturas_Clientes',
    src_object_id: 'obj-facturas',
    src_column: 'ClienteID',
    dst_object_id: 'obj-clientes',
    dst_column: 'ClienteID',
  },
  {
    id: 'fk-asiento-fact',
    database_id: 'db-contabilidad',
    constraint_name: 'FK_Asientos_Facturas',
    src_object_id: 'obj-asientos',
    src_column: 'FacturaID',
    dst_object_id: 'obj-facturas',
    dst_column: 'FacturaID',
  },
]

const DEMO_ROUTINES: RoutineRecord[] = [
  {
    id: 'rtn-cerrar-mes',
    database_id: 'db-contabilidad',
    schema_name: 'dbo',
    name: 'sp_CerrarPeriodoContable',
    routine_type: 'PROCEDURE',
    signature: 'dbo.sp_CerrarPeriodoContable(@Periodo char(6), @Usuario varchar(64))',
    description: 'Cierra el periodo mensual y valida cuadratura entre Facturas y AsientosContables.',
    definition:
      'CREATE PROCEDURE dbo.sp_CerrarPeriodoContable @Periodo char(6), @Usuario varchar(64) AS\nBEGIN\n  SET NOCOUNT ON;\n  SELECT f.FacturaID, f.MontoTotal FROM dbo.Facturas f WHERE f.Estado = \'CONCILIADA\';\nEND',
    is_encrypted: false,
    content_hash: 'h-rtn-1',
    last_seen_at: NOW,
  },
  {
    id: 'rtn-conciliar-pagos',
    database_id: 'db-finanzas',
    schema_name: 'finance',
    name: 'fn_conciliar_transferencias',
    routine_type: 'FUNCTION',
    signature: 'finance.fn_conciliar_transferencias(p_fecha date)',
    description: 'Cruza pagos bancarios con facturas emitidas del ERP.',
    definition:
      'CREATE FUNCTION finance.fn_conciliar_transferencias(p_fecha date) RETURNS integer AS $$\nBEGIN\n  RETURN (SELECT count(*) FROM finance.pagos_conciliados WHERE fecha = p_fecha);\nEND;\n$$ LANGUAGE plpgsql;',
    is_encrypted: false,
    content_hash: 'h-rtn-2',
    last_seen_at: NOW,
  },
]

const DEMO_PRINCIPALS: PrincipalRecord[] = [
  { id: 'pr-ro', server_id: 'srv-erp-sql', database_id: '', name: 'tejonmap_ro', principal_type: 'SQL_LOGIN', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{}' },
  { id: 'pr-bi', server_id: 'srv-erp-sql', database_id: 'db-contabilidad', name: 'rol_reportes_bi', principal_type: 'DATABASE_ROLE', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{}' },
  { id: 'pr-erp', server_id: 'srv-erp-sql', database_id: 'db-contabilidad', name: 'svc_erp_facturacion', principal_type: 'SQL_USER', is_superuser_or_sysadmin: false, is_disabled: false, metadata_json: '{}' },
  { id: 'pr-dba', server_id: 'srv-erp-sql', database_id: '', name: 'dba_guardia', principal_type: 'WINDOWS_LOGIN', is_superuser_or_sysadmin: true, is_disabled: false, metadata_json: '{}' },
]

const DEMO_PERMISSIONS: PermissionRecord[] = [
  { id: 'perm-1', server_id: 'srv-erp-sql', database_id: 'db-contabilidad', principal_id: 'pr-ro', scope_type: 'SERVER', object_name: 'ERP-PROD-SQL', permission_name: 'VIEW ANY DEFINITION', state: 'GRANT' },
  { id: 'perm-2', server_id: 'srv-erp-sql', database_id: 'db-contabilidad', principal_id: 'pr-ro', scope_type: 'OBJECT', object_name: 'dbo.Facturas', permission_name: 'SELECT', state: 'GRANT' },
  { id: 'perm-3', server_id: 'srv-erp-sql', database_id: 'db-contabilidad', principal_id: 'pr-erp', scope_type: 'OBJECT', object_name: 'dbo.Facturas', permission_name: 'INSERT', state: 'GRANT' },
  { id: 'perm-4', server_id: 'srv-erp-sql', database_id: 'db-contabilidad', principal_id: 'pr-erp', scope_type: 'OBJECT', object_name: 'dbo.Facturas', permission_name: 'UPDATE', state: 'GRANT' },
  { id: 'perm-5', server_id: 'srv-erp-sql', database_id: 'db-contabilidad', principal_id: 'pr-bi', scope_type: 'OBJECT', object_name: 'dbo.vw_ResumenMensual', permission_name: 'SELECT', state: 'GRANT' },
]

const DEMO_ANNOTATIONS: AnnotationRecord[] = [
  {
    id: 'ann-1',
    target_kind: 'object',
    target_key: 'srv-erp-sql::ContabilidadDB::dbo.Facturas',
    notes: 'Tabla crítica de cierre contable. No ejecutar reportes pesados entre 23:00 y 01:00 por proceso batch SII.',
    source: 'human',
    revision: 3,
    updated_at: NOW,
  },
  {
    id: 'ann-2',
    target_kind: 'routine',
    target_key: 'srv-erp-sql::ContabilidadDB::dbo.sp_CerrarPeriodoContable',
    notes: 'Ejecutado el día 2 hábil de cada mes por Finanzas. Valida cuadratura antes de bloquear asientos.',
    source: 'human',
    revision: 2,
    updated_at: NOW,
  },
  {
    id: 'ann-3',
    target_kind: 'object',
    target_key: 'srv-fin-pg::FinanzasCore::finance.pagos_conciliados',
    notes: 'Borrador IA: Almacena conciliación bancaria diaria sincronizada con ContabilidadDB vía postgres_fdw.',
    source: 'ai_draft',
    revision: 1,
    updated_at: NOW,
  },
]

const DEMO_BOOKMARKS: CatalogBookmarkRecord[] = [
  {
    id: 'bm-1',
    server_id: 'srv-erp-sql',
    database_id: 'db-contabilidad',
    target_kind: 'object',
    target_id: 'obj-facturas',
    label: 'dbo.Facturas (Cierre mensual)',
    group_name: 'Cierre Contable',
    tags: ['facturacion', 'critico', 'sii'],
    is_favorite: true,
    recommended_account: 'tejonmap_ro',
    notes: 'Tabla principal para auditoría tributaria y conciliación.',
    created_at: NOW,
    updated_at: NOW,
  },
  {
    id: 'bm-2',
    server_id: 'srv-fin-pg',
    database_id: 'db-finanzas',
    target_kind: 'object',
    target_id: 'obj-pagos',
    label: 'finance.pagos_conciliados',
    group_name: 'Tesorería',
    tags: ['pagos', 'fdw'],
    is_favorite: true,
    recommended_account: 'tejonmap_ro',
    notes: 'Destino principal de conciliación bancaria.',
    created_at: NOW,
    updated_at: NOW,
  },
]

const DEMO_DEPENDENCIES: CatalogDependencyRecord[] = [
  {
    id: 'dep-1',
    source_kind: 'object',
    source_key: 'srv-erp-sql::ContabilidadDB::dbo.Facturas',
    target_kind: 'object',
    target_key: 'srv-fin-pg::FinanzasCore::finance.pagos_conciliados',
    notes: 'Sincronización nocturna de facturas emitidas hacia conciliación bancaria.',
    source: 'human',
    updated_at: NOW,
  },
  {
    id: 'dep-2',
    source_kind: 'object',
    source_key: 'srv-erp-sql::VentasDB::dbo.Pedidos',
    target_kind: 'object',
    target_key: 'srv-erp-sql::ContabilidadDB::dbo.Facturas',
    notes: 'Pedidos aprobados generan la emisión automática de facturas.',
    source: 'human',
    updated_at: NOW,
  },
]

const DEMO_SAVED_QUERIES: SavedQueryRecord[] = [
  {
    id: 'sq-1',
    server_id: 'srv-erp-sql',
    database_id: 'db-contabilidad',
    database_name: 'ContabilidadDB',
    title: 'Facturas emitidas últimos 30 días por estado',
    description: 'Control diario de cuadratura entre emisión SII y conciliación bancaria.',
    sql_text:
      'SELECT TOP 100\n  f.Estado,\n  COUNT(*) AS Cantidad,\n  SUM(f.MontoTotal) AS MontoTotal\nFROM dbo.Facturas f\nWHERE f.FechaEmision >= DATEADD(DAY, -30, CAST(GETDATE() AS date))\nGROUP BY f.Estado\nORDER BY MontoTotal DESC;',
    group_name: 'Cierre Contable',
    tags: ['cierre', 'facturas', 'ro'],
    is_favorite: true,
    related_routine_id: 'rtn-cerrar-mes',
    recommended_account: 'tejonmap_ro',
    created_at: NOW,
    updated_at: NOW,
  },
  {
    id: 'sq-2',
    server_id: 'srv-fin-pg',
    database_id: 'db-finanzas',
    database_name: 'FinanzasCore',
    title: 'Resumen de pagos conciliados por banco',
    description: 'Verificación de transferencias liquidadas del día.',
    sql_text:
      'SELECT banco, COUNT(*) AS operaciones, SUM(monto) AS total_clp\nFROM finance.pagos_conciliados\nWHERE fecha >= CURRENT_DATE - INTERVAL \'7 days\'\nGROUP BY banco\nORDER BY total_clp DESC\nLIMIT 50;',
    group_name: 'Tesorería',
    tags: ['pagos', 'postgres'],
    is_favorite: false,
    related_routine_id: 'rtn-conciliar-pagos',
    recommended_account: 'tejonmap_ro',
    created_at: NOW,
    updated_at: NOW,
  },
]

const DEMO_PRESETS: ContextPresetRecord[] = [
  {
    id: 'preset-cierre',
    name: 'Paquete Cierre Contable Mensual',
    description: 'Tablas núcleo de facturación, clientes y SP de cierre con hosts anonimizados.',
    selection_json: JSON.stringify({
      object_ids: ['obj-facturas', 'obj-clientes', 'obj-asientos'],
      routine_ids: ['rtn-cerrar-mes'],
    }),
    format: 'markdown',
    redact_hosts: true,
    created_at: NOW,
    updated_at: NOW,
  },
]

const DEMO_WORKSPACES: WorkspaceInfo[] = [
  {
    id: 'default',
    name: 'Producción Corporativa',
    is_default: true,
    is_active: true,
    server_count: 3,
    annotation_count: 3,
    source_author: 'mscott',
    imported_at: NOW,
  },
  {
    id: 'ws-qa-finanzas',
    name: 'Auditoría Finanzas Q4',
    is_default: false,
    is_active: false,
    server_count: 2,
    annotation_count: 14,
    source_author: 'equipo-dba',
    imported_at: '2026-12-03T10:15:00Z',
  },
]

const DEMO_AUDIT_LOG: SecurityAuditRecord[] = [
  {
    seq: 12,
    id: 'aud-12',
    occurred_at: NOW,
    event_type: 'server_audit_green',
    severity: 'info',
    workspace_id: 'default',
    actor_os: 'CORP\\mscott',
    server_id: 'srv-erp-sql',
    server_name: 'ERP-PROD-SQL',
    database_name: 'ContabilidadDB',
    summary: 'Auditoría RO aprobada (GREEN) en ERP-PROD-SQL con cuenta tejonmap_ro.',
    details_json: '{"status":"green"}',
    prev_hash: 'a1b2c3d4',
    entry_hash: 'e5f6a7b8',
  },
  {
    seq: 11,
    id: 'aud-11',
    occurred_at: '2026-12-07T14:05:00Z',
    event_type: 'amber_override_granted',
    severity: 'warn',
    workspace_id: 'default',
    actor_os: 'CORP\\mscott',
    server_id: 'srv-legacy-sql',
    server_name: 'LEGACY-2012',
    database_name: 'ArchivoERP',
    summary: 'Override AMBER temporal (24h) otorgado bajo ticket CHG-2026-0418.',
    details_json: '{"ticket":"CHG-2026-0418","mode":"timed_24h"}',
    prev_hash: '99887766',
    entry_hash: 'a1b2c3d4',
  },
]

const DEMO_UPDATE_CHECK: UpdateCheckResult = {
  current_version: '2.21.0',
  latest_version: '2.22.0',
  update_available: true,
  release_notes:
    '## v2.22.0\n\n### Español\n- Aplicaciones impactadas en Cascada SQL e Historial & Cambios con salto directo y exportación a Markdown/HTML/JSON/IA.\n- Filtro por rango de fechas y accesos rápidos (7 y 30 días) en Historial & Cambios.\n- Capturas actualizadas de los 11 módulos en el Centro de Ayuda y sitio web.\n',
  release_url: 'https://github.com/MscottB/TejonMap/releases/tag/v2.22.0',
  published_at: NOW,
  installer_name: 'TejonMap-2.22.0-windows-amd64-setup.exe',
  installer_size: 19842100,
  install_mode: 'installed',
  checked_at: NOW,
}

const DEMO_ACCESS_ACCOUNTS: AccessAccountSummary[] = [
  {
    principal: {
      id: 'acc-app-erp',
      server_id: 'srv-erp-sql',
      database_id: 'db-contabilidad',
      name: 'svc_facturacion_app',
      principal_type: 'SQL_LOGIN',
      is_disabled: false,
      is_superuser_or_sysadmin: false,
      metadata_json: '{}',
    },
    database_name: 'ContabilidadDB',
    is_system: false,
    access_level: 'write',
    inherited_roles: ['db_datareader', 'db_datawriter'],
    databases: ['ContabilidadDB', 'VentasDB'],
    routine_count: 14,
    object_count: 28,
    permission_count: 42,
    active_session_count: 6,
    observed_apps: ['ERP-Facturacion-API', 'Worker-Cierre'],
    custody_key: 'srv-erp-sql::server::svc_facturacion_app',
    custody: {
      assigned_to: 'Equipo Facturación ERP',
      owner_area: 'Finanzas & Core',
      ticket_ref: 'CHG-2026-0194',
      granted_at: '2026-08-12',
      purpose: 'Lectura y escritura operativa de facturación tributaria.',
      notes: 'Rotación trimestral gestionada vía bóveda corporativa.',
      updated_at: NOW,
    },
  },
  {
    principal: {
      id: 'acc-bi-reader',
      server_id: 'srv-erp-sql',
      database_id: 'db-contabilidad',
      name: 'svc_bi_reporting',
      principal_type: 'SQL_LOGIN',
      is_disabled: false,
      is_superuser_or_sysadmin: false,
      metadata_json: '{}',
    },
    database_name: 'ContabilidadDB',
    is_system: false,
    access_level: 'execute',
    inherited_roles: ['db_datareader'],
    databases: ['ContabilidadDB'],
    routine_count: 8,
    object_count: 12,
    permission_count: 20,
    active_session_count: 2,
    observed_apps: ['PowerBI-Gateway'],
    custody_key: 'srv-erp-sql::server::svc_bi_reporting',
    custody: {
      assigned_to: 'Ana Morales (Analítica)',
      owner_area: 'BI & Reporting',
      ticket_ref: 'INC-2026-0842',
      granted_at: '2026-09-20',
      purpose: 'Ejecución de SPs de extracción y lectura de vistas gerenciales.',
      notes: 'Solo lectura + EXECUTE sobre vistas y SPs de reporte.',
      updated_at: NOW,
    },
  },
  {
    principal: {
      id: 'acc-tejon-ro',
      server_id: 'srv-erp-sql',
      database_id: '',
      name: 'tejonmap_ro',
      principal_type: 'SQL_LOGIN',
      is_disabled: false,
      is_superuser_or_sysadmin: false,
      metadata_json: '{}',
    },
    database_name: '',
    is_system: false,
    access_level: 'read',
    inherited_roles: [],
    databases: ['ContabilidadDB', 'VentasDB'],
    routine_count: 0,
    object_count: 4,
    permission_count: 6,
    active_session_count: 1,
    observed_apps: ['TejonMap'],
    custody_key: 'srv-erp-sql::server::tejonmap_ro',
    custody: {
      assigned_to: 'Arquitectura de Datos',
      owner_area: 'TI / Gobierno',
      ticket_ref: 'SEC-2026-0112',
      granted_at: '2026-10-05',
      purpose: 'Auditoría de metadatos y documentación en solo lectura.',
      notes: 'Sin permisos de escritura; cuenta recomendada en VERDE.',
      updated_at: NOW,
    },
  },
  {
    principal: {
      id: 'acc-dba-ops',
      server_id: 'srv-erp-sql',
      database_id: '',
      name: 'CORP\\dba_operaciones',
      principal_type: 'WINDOWS_GROUP',
      is_disabled: false,
      is_superuser_or_sysadmin: true,
      metadata_json: '{}',
    },
    database_name: '',
    is_system: false,
    access_level: 'admin',
    inherited_roles: ['sysadmin'],
    databases: ['ContabilidadDB', 'VentasDB'],
    routine_count: 22,
    object_count: 45,
    permission_count: 67,
    active_session_count: 1,
    observed_apps: ['SSMS'],
    custody_key: 'srv-erp-sql::server::corp\\dba_operaciones',
    custody: null,
  },
]

const DEMO_BASELINES: BaselineRecord[] = [
  {
    id: 'bl-pre-deploy-42',
    server_id: 'srv-erp-sql',
    database_id: 'db-contabilidad',
    server_name: 'ERP-PROD-SQL',
    engine: 'mssql',
    database_name: 'ContabilidadDB',
    label: 'Pre-despliegue ERP v4.2',
    category: 'pre_deploy',
    notes: 'Línea base congelada antes de migración de folio electrónico y ajuste de SP de cierre.',
    created_at: '2026-12-06T22:15:00Z',
    schema_hash: '8f3e21b9c04a7d1e5f90ab3c2d81e4f6a0b2c3d4e5f60718293a4b5c6d7e8f90',
    content_hash: 'c4a912e3f8014b5d9a6c7e2f1a3b4c5d6e7f8091a2b3c4d5e6f708192a3b4c5d',
    payload_bytes: 18420,
    summary: {
      tables: 64,
      views: 18,
      columns: 712,
      foreign_keys: 49,
      routines: 93,
      permissions: 128,
      role_memberships: 24,
      annotations: 36,
      uncompressed_bytes: 94210,
    },
  },
  {
    id: 'bl-audit-q4',
    server_id: 'srv-fin-pg',
    database_id: 'db-finanzas',
    server_name: 'FINANZAS-PG16',
    engine: 'postgres',
    database_name: 'FinanzasCore',
    label: 'Auditoría trimestral Q4',
    category: 'audit',
    notes: 'Fotografía de cierre de auditoría externa sin datos operativos.',
    created_at: '2026-12-01T09:00:00Z',
    schema_hash: '5b2d90e1f4a3c8d7e6f5a4b3c2d1e0f9a8b7c6d5e4f3a2b1c0d9e8f7a6b5c4d3',
    content_hash: '1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f708192a3b4c5d6e7f809',
    payload_bytes: 12940,
    summary: {
      tables: 41,
      views: 11,
      columns: 438,
      foreign_keys: 34,
      routines: 52,
      permissions: 84,
      role_memberships: 16,
      annotations: 19,
      uncompressed_bytes: 63800,
    },
  },
  {
    id: 'bl-ecom-mysql',
    server_id: 'srv-ecom-mysql',
    database_id: 'db-tienda',
    server_name: 'ECOMMERCE-MY8',
    engine: 'mysql',
    database_name: 'TiendaOnlineDB',
    label: 'Post-migración Checkout MySQL 8.4',
    category: 'migration',
    notes: 'Esquema verificado tras actualización a MySQL 8.4 LTS.',
    created_at: '2026-12-05T18:40:00Z',
    schema_hash: '7c6d5e4f3a2b1c0d9e8f7a6b5c4d3e2f1a0b9c8d7e6f5a4b3c2d1e0f9a8b7c6d',
    content_hash: '9f8e7d6c5b4a392817263544536271809f8e7d6c5b4a39281726354453627180',
    payload_bytes: 15110,
    summary: {
      tables: 52,
      views: 9,
      columns: 510,
      foreign_keys: 39,
      routines: 34,
      permissions: 62,
      role_memberships: 12,
      annotations: 14,
      uncompressed_bytes: 74900,
    },
  },
]

const DEMO_DIFF_REPORT: DiffReport = {
  left: {
    kind: 'baseline',
    id: 'bl-pre-deploy-42',
    label: 'Pre-despliegue ERP v4.2',
    server_name: 'ERP-PROD-SQL',
    engine: 'mssql',
    database_name: 'ContabilidadDB',
    captured_at: '2026-12-06T22:15:00Z',
    schema_hash: '8f3e21b9c04a7d1e',
    category: 'pre_deploy',
  },
  right: {
    kind: 'current_db',
    id: 'db-contabilidad',
    label: '',
    server_name: 'ERP-PROD-SQL',
    engine: 'mssql',
    database_name: 'ContabilidadDB',
    captured_at: NOW,
    schema_hash: '9a4f32c1d15b8e2f',
  },
  options: {
    ignore_whitespace: true,
    ignore_comments: true,
    ignore_schema: false,
    normalize_self_db_name: false,
    include_permissions: true,
  },
  generated_at: NOW,
  summary: {
    total_changes: 4,
    breaking_count: 2,
    warning_count: 1,
    info_count: 1,
    objects_added: 0,
    objects_removed: 0,
    objects_modified: 1,
    objects_unchanged: 63,
    columns_added: 1,
    columns_removed: 0,
    columns_modified: 1,
    foreign_keys_added: 0,
    foreign_keys_removed: 0,
    routines_added: 0,
    routines_removed: 0,
    routines_modified: 1,
    routines_unchanged: 92,
    permissions_added: 0,
    permissions_removed: 1,
    permissions_modified: 0,
    memberships_added: 0,
    memberships_removed: 0,
    same_schema_hash: false,
    cross_database: false,
    cross_engine: false,
  },
  objects: [
    {
      key: 'dbo.Facturas',
      schema_name: 'dbo',
      name: 'Facturas',
      object_type: 'TABLE',
      change: 'modified',
      severity: 'breaking',
      reasons: ['column_modified', 'column_added'],
      before_col_count: 6,
      after_col_count: 7,
      column_diffs: [
        {
          column_name: 'FolioSII',
          change: 'modified',
          severity: 'breaking',
          reasons: ['data_type_changed'],
          before: { name: 'FolioSII', ordinal_pos: 3, data_type: 'varchar(32)', is_nullable: false, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
          after: { name: 'FolioSII', ordinal_pos: 3, data_type: 'varchar(64)', is_nullable: false, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
        },
        {
          column_name: 'CanalEmision',
          change: 'added',
          severity: 'info',
          reasons: ['column_added'],
          after: { name: 'CanalEmision', ordinal_pos: 7, data_type: 'varchar(16)', is_nullable: true, is_pk: false, default_expr: '', description: '', check_or_enum_values: '' },
        },
      ],
    },
  ],
  foreign_keys: [],
  routines: [
    {
      key: 'dbo.sp_CerrarPeriodoContable',
      schema_name: 'dbo',
      name: 'sp_CerrarPeriodoContable',
      routine_type: 'PROCEDURE',
      change: 'modified',
      severity: 'warning',
      reasons: ['body_changed'],
      signature_before: '(@Periodo char(6), @Usuario varchar(64))',
      signature_after: '(@Periodo char(6), @Usuario varchar(64))',
      added_lines: 2,
      removed_lines: 1,
      hunks: [
        { kind: 'context', old_line: 4, new_line: 4, text: 'SELECT f.FacturaID, f.FolioSII, f.MontoTotal' },
        { kind: 'remove', old_line: 5, new_line: 0, text: "FROM dbo.Facturas f WHERE f.Estado = 'CONCILIADA';" },
        { kind: 'add', old_line: 0, new_line: 5, text: "FROM dbo.Facturas f WHERE f.Estado IN ('CONCILIADA', 'RECTIFICADA')" },
        { kind: 'add', old_line: 0, new_line: 6, text: '  AND f.CanalEmision IS NOT NULL;' },
      ],
    },
  ],
  permissions: [
    {
      principal_name: 'svc_bi_reporting',
      principal_type: 'SQL_LOGIN',
      scope_type: 'OBJECT',
      object_name: 'dbo.Facturas',
      permission_name: 'SELECT',
      change: 'removed',
      severity: 'breaking',
      state_before: 'GRANT',
    },
  ],
  role_memberships: [],
  notes: [],
  impacted_apps: [
    {
      id: 'app-erp-contable',
      name: 'Portal ERP Contable',
      kind: 'application',
      environment: 'production',
      criticality: 'critical',
      match_scope: 'direct',
      matched_assets: ['dbo.Facturas', 'dbo.sp_CerrarPeriodoContable'],
      breaking_hits: 1,
      warning_hits: 1,
      info_hits: 0,
    },
    {
      id: 'app-sii-facturacion',
      name: 'Servicio Facturación SII',
      kind: 'service',
      environment: 'production',
      criticality: 'high',
      match_scope: 'direct',
      matched_assets: ['dbo.Facturas'],
      breaking_hits: 1,
      warning_hits: 0,
      info_hits: 0,
    },
  ],
}

const DEMO_APPLICATIONS: ApplicationRecord[] = [
  {
    id: 'app-erp-contable',
    name: 'Portal ERP Contable',
    slug: 'portal-erp-contable',
    kind: 'application',
    environment: 'production',
    criticality: 'critical',
    lifecycle: 'active',
    owner: 'Equipo Finanzas & ERP',
    repo_url: 'https://git.corp.local/erp/portal-contable',
    tags: ['finanzas', 'erp', 'cierre-mensual'],
    notes: 'Plataforma central de contabilidad, conciliación de pagos y cierre tributario mensual.',
    asset_count: 5,
    created_at: NOW,
    updated_at: NOW,
  },
  {
    id: 'app-sii-facturacion',
    name: 'Servicio Facturación SII',
    slug: 'servicio-facturacion-sii',
    kind: 'service',
    environment: 'production',
    criticality: 'critical',
    lifecycle: 'active',
    owner: 'Integraciones Tributarias',
    repo_url: 'https://git.corp.local/integraciones/sii-dte',
    tags: ['dte', 'sii', 'facturacion'],
    notes: 'Emite y timbra documentos electrónicos leyendo y actualizando dbo.Facturas.',
    asset_count: 3,
    created_at: NOW,
    updated_at: NOW,
  },
  {
    id: 'app-tienda-b2c',
    name: 'Tienda Online B2C',
    slug: 'tienda-online-b2c',
    kind: 'platform',
    environment: 'production',
    criticality: 'high',
    lifecycle: 'active',
    owner: 'Comercio Digital',
    repo_url: 'https://git.corp.local/ecom/tienda-web',
    tags: ['ecommerce', 'mysql'],
    notes: 'Canal de ventas web sobre MySQL 8 con sincronización de pedidos hacia ERP.',
    asset_count: 2,
    created_at: NOW,
    updated_at: NOW,
  },
  {
    id: 'app-logistica-despachos',
    name: 'Portal Logística & Despachos',
    slug: 'portal-logistica-despachos',
    kind: 'application',
    environment: 'production',
    criticality: 'medium',
    lifecycle: 'active',
    owner: 'Operaciones y Flota',
    repo_url: 'https://git.corp.local/ops/despachos',
    tags: ['logistica', 'mariadb'],
    notes: 'Seguimiento de rutas, guías de despacho y entregas en terreno sobre MariaDB.',
    asset_count: 2,
    created_at: NOW,
    updated_at: NOW,
  },
]

const DEMO_APP_DETAILS: Record<string, ApplicationDetailView> = {
  'app-erp-contable': {
    application: DEMO_APPLICATIONS[0]!,
    assets: [
      {
        id: 'aa-1',
        application_id: 'app-erp-contable',
        asset_kind: 'database',
        asset_key: 'db:srv-erp-sql:ContabilidadDB',
        display_name: 'ContabilidadDB',
        usage_role: 'owner',
        notes: 'Base transaccional principal del módulo contable.',
        created_at: NOW,
        updated_at: NOW,
        resolved: true,
        server_id: 'srv-erp-sql',
        server_name: 'ERP-PROD-SQL',
        engine: 'mssql',
        database_id: 'db-contabilidad',
        database_name: 'ContabilidadDB',
        shared_with_apps: [],
      },
      {
        id: 'aa-2',
        application_id: 'app-erp-contable',
        asset_kind: 'object',
        asset_key: 'obj:srv-erp-sql:ContabilidadDB:dbo:Facturas',
        display_name: 'ContabilidadDB · dbo.Facturas',
        usage_role: 'read_write',
        notes: 'Tabla compartida con el servicio de emisión DTE.',
        created_at: NOW,
        updated_at: NOW,
        resolved: true,
        server_id: 'srv-erp-sql',
        server_name: 'ERP-PROD-SQL',
        engine: 'mssql',
        database_id: 'db-contabilidad',
        database_name: 'ContabilidadDB',
        object_id: 'obj-facturas',
        object_type: 'TABLE',
        shared_with_apps: [{ id: 'app-sii-facturacion', name: 'Servicio Facturación SII', criticality: 'critical', usage_role: 'read_write' }],
      },
      {
        id: 'aa-3',
        application_id: 'app-erp-contable',
        asset_kind: 'routine',
        asset_key: 'rt:srv-erp-sql:ContabilidadDB:dbo:sp_CerrarPeriodoContable',
        display_name: 'ContabilidadDB · dbo.sp_CerrarPeriodoContable',
        usage_role: 'execute',
        notes: 'Proceso de cierre contable ejecutado al fin de cada mes.',
        created_at: NOW,
        updated_at: NOW,
        resolved: true,
        server_id: 'srv-erp-sql',
        server_name: 'ERP-PROD-SQL',
        engine: 'mssql',
        database_id: 'db-contabilidad',
        database_name: 'ContabilidadDB',
        routine_id: 'rtn-cerrar-mes',
        routine_type: 'PROCEDURE',
        shared_with_apps: [{ id: 'app-sii-facturacion', name: 'Servicio Facturación SII', criticality: 'critical', usage_role: 'execute' }],
      },
      {
        id: 'aa-4',
        application_id: 'app-erp-contable',
        asset_kind: 'database',
        asset_key: 'db:srv-fin-pg:FinanzasCore',
        display_name: 'FinanzasCore',
        usage_role: 'read',
        notes: 'Consulta conciliación bancaria en PostgreSQL.',
        created_at: NOW,
        updated_at: NOW,
        resolved: true,
        server_id: 'srv-fin-pg',
        server_name: 'FINANZAS-PG16',
        engine: 'postgres',
        database_id: 'db-finanzas',
        database_name: 'FinanzasCore',
        shared_with_apps: [],
      },
      {
        id: 'aa-5',
        application_id: 'app-erp-contable',
        asset_kind: 'external',
        asset_key: 'ext:api-banco-central',
        display_name: 'API Indicadores Banco Central',
        usage_role: 'uses',
        notes: 'Obtención diaria de UF y tipo de cambio.',
        created_at: NOW,
        updated_at: NOW,
        resolved: true,
        shared_with_apps: [],
      },
    ],
    summary: {
      total_assets: 5,
      server_count: 0,
      database_count: 2,
      object_count: 1,
      routine_count: 1,
      principal_count: 0,
      external_count: 1,
      unresolved_count: 0,
      shared_asset_count: 2,
    },
  },
}

const DEMO_APP_COVERAGE: ApplicationCoverageReport = {
  total_applications: 4,
  total_mapped_assets: 12,
  shared_assets_count: 2,
  total_user_databases: 6,
  covered_user_databases: 5,
  uncovered_user_databases: 1,
  by_kind: { application: 2, service: 1, platform: 1 },
  by_environment: { production: 4 },
  by_criticality: { critical: 2, high: 1, medium: 1 },
  by_lifecycle: { active: 4 },
  shared_assets: [
    {
      asset_kind: 'object',
      asset_key: 'obj:srv-erp-sql:ContabilidadDB:dbo:Facturas',
      display_name: 'ContabilidadDB · dbo.Facturas',
      server_name: 'ERP-PROD-SQL',
      database_name: 'ContabilidadDB',
      resolved: true,
      applications: [
        { id: 'app-erp-contable', name: 'Portal ERP Contable', criticality: 'critical', usage_role: 'read_write' },
        { id: 'app-sii-facturacion', name: 'Servicio Facturación SII', criticality: 'critical', usage_role: 'read_write' },
      ],
    },
  ],
  unmapped_databases: [
    {
      server_id: 'srv-legacy-sql',
      server_name: 'LEGACY-2012',
      engine: 'mssql',
      database_id: 'db-archivo',
      database_name: 'ArchivoERP',
      asset_key: 'db:srv-legacy-sql:ArchivoERP',
    },
  ],
}

const DEMO_APP_SUGGESTIONS: ApplicationAssetSuggestion[] = [
  {
    asset_kind: 'object',
    asset_key: 'obj:srv-erp-sql:ContabilidadDB:dbo:AsientosContables',
    display_name: 'ContabilidadDB · dbo.AsientosContables',
    server_name: 'ERP-PROD-SQL',
    database_name: 'ContabilidadDB',
    suggested_role: 'read_write',
    confidence: 'high',
    reason_code: 'name_match',
    reason_detail: 'Coincidencia con etiqueta «contable» en el nombre del objeto.',
  },
]

export function createCaptureDemoApi(): TejonApi {
  const base = createFallbackMockApi()
  const appStatus: AppStatus = {
    disclaimer_accepted: true,
    disclaimer_accepted_at: NOW,
    eula_version: '2026-12-inkun-v1',
    passphrase_enabled: true,
    vault_unlocked: true,
    app_version: '2.22.0',
    git_commit: 'help-demo',
    build_date: '2026-12-15',
    locale: 'es',
    active_workspace_id: 'default',
    active_workspace_name: 'Producción Corporativa',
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

  const logbookState = () => ({
    servers: DEMO_SERVERS,
    databases: DEMO_DATABASES,
    annotations: DEMO_ANNOTATIONS,
    dependencies: DEMO_DEPENDENCIES,
    bookmarks: DEMO_BOOKMARKS,
    savedQueries: DEMO_SAVED_QUERIES,
  })

  return {
    ...base,
    async getAppStatus() {
      return { ...appStatus }
    },
    async listServers() {
      return DEMO_SERVERS.map((s) => ({ ...s }))
    },
    async listServerDatabases(serverID: string) {
      return DEMO_DATABASES.filter((d) => !serverID || d.server_id === serverID).map((d) => ({ ...d }))
    },
    async listDatabaseCatalog(databaseID: string) {
      const db = DEMO_DATABASES.find((d) => d.id === databaseID) ?? DEMO_DATABASES[0]!
      return {
        database: { ...db },
        objects: DEMO_OBJECTS.filter((o) => o.database_id === db.id).map((o) => ({ ...o })),
        routines: DEMO_ROUTINES.filter((r) => r.database_id === db.id).map((r) => ({ ...r })),
      }
    },
    async searchCatalog(query: string) {
      const q = query.trim().toLowerCase()
      return {
        query,
        objects: DEMO_OBJECTS.filter(
          (o) => !q || o.name.toLowerCase().includes(q) || o.description.toLowerCase().includes(q)
        ).map((o) => {
          const db = DEMO_DATABASES.find((d) => d.id === o.database_id) ?? DEMO_DATABASES[0]!
          const srv = DEMO_SERVERS.find((s) => s.id === db.server_id) ?? DEMO_SERVERS[0]!
          return { ...o, server_id: srv.id, server_name: srv.name, database_name: db.name }
        }),
        columns: [],
        routines: DEMO_ROUTINES.map((r) => {
          const db = DEMO_DATABASES.find((d) => d.id === r.database_id) ?? DEMO_DATABASES[0]!
          const srv = DEMO_SERVERS.find((s) => s.id === db.server_id) ?? DEMO_SERVERS[0]!
          return {
            id: r.id,
            database_id: db.id,
            server_id: srv.id,
            server_name: srv.name,
            database_name: db.name,
            schema_name: r.schema_name,
            name: r.name,
            routine_type: r.routine_type,
            signature: r.signature,
            description: r.description,
          }
        }),
        annotations: DEMO_ANNOTATIONS,
      }
    },
    async getObjectDetail(objectID: string): Promise<ObjectDetail> {
      const obj = DEMO_OBJECTS.find((o) => o.id === objectID) ?? DEMO_OBJECTS[0]!
      const db = DEMO_DATABASES.find((d) => d.id === obj.database_id) ?? DEMO_DATABASES[0]!
      const srv = DEMO_SERVERS.find((s) => s.id === db.server_id) ?? DEMO_SERVERS[0]!
      const cols = DEMO_COLUMNS[obj.id] ?? DEMO_COLUMNS['obj-facturas'] ?? []
      return {
        object: { ...obj },
        database: { ...db },
        server: { ...srv },
        columns: cols.map((c) => ({ ...c })),
        foreign_keys: DEMO_FKS.filter((fk) => fk.src_object_id === obj.id || fk.dst_object_id === obj.id),
        annotations: DEMO_ANNOTATIONS.filter((a) => a.target_key.includes(obj.name)),
        annotation_key: `${srv.id}::${db.name}::${obj.schema_name}.${obj.name}`,
        column_annotation_keys: {},
      }
    },
    async getRoutineDetail(routineID: string) {
      return DEMO_ROUTINES.find((r) => r.id === routineID) ?? DEMO_ROUTINES[0]!
    },
    async findReferencingRoutines() {
      return [
        {
          routine_id: 'rtn-cerrar-mes',
          schema_name: 'dbo',
          routine_name: 'sp_CerrarPeriodoContable',
          routine_type: 'PROCEDURE',
          access_kind: 'READ',
          has_conditional_logic: true,
          snippets: ["SELECT f.FacturaID, f.MontoTotal FROM dbo.Facturas f WHERE f.Estado = 'CONCILIADA';"],
        },
      ]
    },
    async getObjectLineage(objectID: string) {
      const job = {
        id: 'act-job-1', server_id: 'demo', kind: 'job', database_name: '', schema_name: '', name: 'Carga nocturna Sabana',
        enabled: true, run_count: 30, fail_count: 3, window_seconds: 30 * 86400, last_run_at: '2026-12-10 03:00',
        last_status: 'failed', last_failed_at: '2026-12-10 03:04', last_error: 'Paso 2: Timeout expired. The timeout period elapsed.', captured_at: '2026-12-10T12:00:00Z',
      }
      const rt = (id: string, name: string, extra: Record<string, unknown>) => ({
        routine_id: id, database_id: 'db-demo', database_name: 'FinanzasDB', schema_name: 'dbo', name, routine_type: 'PROCEDURE',
        reads: [], writes: [], external: [], called_by: [], jobs: [], activity: null, ...extra,
      })
      return {
        object_id: objectID, database_name: 'FinanzasDB', schema_name: 'dbo', name: 'Sabana',
        routine_stats_captured: true, job_stats_captured: true,
        writers: [
          rt('rtn-cerrar-mes', 'usp_CargaSabana', {
            reads: ['dbo.Clientes', 'dbo.Facturas', 'dbo.Pagos'], external: ['CRM.dbo.Contactos'], called_by: ['dbo.usp_ProcesoNocturno'],
            jobs: [{ name: job.name, step_name: 'Paso 2', via: 'dbo.usp_ProcesoNocturno', activity: job }],
            activity: { ...job, id: 'act-rt-1', kind: 'routine', database_name: 'FinanzasDB', schema_name: 'dbo', name: 'usp_CargaSabana', fail_count: 0, last_status: '', last_error: '', last_failed_at: '' },
          }),
          rt('rtn-ajuste', 'usp_AjusteSabana', { reads: ['dbo.Ajustes'] }),
        ],
        readers: [
          rt('rtn-reporte', 'usp_ReporteGerencial', { writes: ['dbo.ReporteMensual'] }),
          rt('rtn-export', 'usp_ExportaBI', { database_name: 'ReportingDWH', writes: ['dwh.FactVentas'] }),
        ],
      }
    },
    async getRoutineLineage(routineID: string) {
      return {
        routine_id: routineID, database_id: 'db-demo', database_name: 'FinanzasDB', schema_name: 'dbo', name: 'usp_CargaSabana', routine_type: 'PROCEDURE',
        reads: ['dbo.Clientes', 'dbo.Facturas'], writes: ['dbo.Sabana'], external: [], called_by: ['dbo.usp_ProcesoNocturno'], jobs: [], activity: null,
      }
    },
    async getServerActivity(serverID: string) {
      const base = { server_id: serverID, database_name: '', schema_name: '', enabled: true, last_failed_at: '', last_error: '', captured_at: '2026-12-10T12:00:00Z' }
      return {
        routine_captured_at: '2026-12-10T12:00:00Z',
        job_captured_at: '2026-12-10T12:00:00Z',
        stats: [
          { ...base, id: 'a1', kind: 'job', name: 'Carga nocturna Sabana', run_count: 30, fail_count: 3, window_seconds: 30 * 86400, last_run_at: '2026-12-10 03:00', last_status: 'failed', last_failed_at: '2026-12-10 03:04', last_error: 'Paso 2: Timeout expired. The timeout period elapsed.' },
          { ...base, id: 'a2', kind: 'job', name: 'Respaldo diferencial', run_count: 120, fail_count: 0, window_seconds: 30 * 86400, last_run_at: '2026-12-10 06:00', last_status: 'succeeded' },
          { ...base, id: 'a3', kind: 'job', name: 'Limpieza histórica', enabled: false, run_count: 0, fail_count: 0, window_seconds: 0, last_run_at: '', last_status: '' },
          { ...base, id: 'a4', kind: 'routine', database_name: 'FinanzasDB', schema_name: 'dbo', name: 'usp_CargaSabana', run_count: 30, fail_count: 0, window_seconds: 30 * 86400, last_run_at: '2026-12-10 03:00', last_status: '' },
          { ...base, id: 'a5', kind: 'routine', database_name: 'FinanzasDB', schema_name: 'dbo', name: 'usp_ConsultaSaldo', run_count: 86400, fail_count: 0, window_seconds: 30 * 86400, last_run_at: '2026-12-10 11:59', last_status: '' },
        ],
      }
    },
    async listPrincipals(_serverID: string, query: string) {
      const q = query.trim().toLowerCase()
      return DEMO_PRINCIPALS.filter((p) => !q || p.name.toLowerCase().includes(q))
    },
    async queryPrincipalAccess(principalID: string) {
      const principal = DEMO_PRINCIPALS.find((p) => p.id === principalID) ?? DEMO_PRINCIPALS[0]!
      return {
        principal,
        inherited_roles: [DEMO_PRINCIPALS[1]!],
        permissions: DEMO_PERMISSIONS.filter((p) => p.principal_id === principal.id || principal.id === 'pr-ro'),
      }
    },
    async queryTargetAccess(serverID: string, dbName: string, objectName: string) {
      return {
        server_id: serverID || 'srv-erp-sql',
        db_name: dbName || 'ContabilidadDB',
        object_name: objectName || 'dbo.Facturas',
        entries: [
          ...DEMO_PERMISSIONS.slice(1, 4).map((perm) => ({
            principal: DEMO_PRINCIPALS.find((p) => p.id === perm.principal_id) ?? DEMO_PRINCIPALS[0]!,
            permission: perm,
            scope: 'object',
          })),
          {
            principal: DEMO_PRINCIPALS[3]!,
            permission: { id: 'implicit:sysadmin', server_id: 'srv-erp-sql', database_id: '', principal_id: '', scope_type: 'IMPLICIT', object_name: '', permission_name: 'CONTROL', state: 'GRANT' },
            via_role: 'sysadmin',
            scope: 'implicit_role',
          },
        ],
      }
    },
    async getGraph(level: number) {
      const nodes: GraphNode[] = [
        {
          id: 'srv-erp-sql',
          type: 'server',
          label: 'ERP-PROD-SQL',
          engine: 'mssql',
          provenance: 'live_db',
          data: { host: 'sql-erp-01.corp.local', database_count: 2, status: 'green' },
        },
        {
          id: 'srv-fin-pg',
          type: 'server',
          label: 'FINANZAS-PG16',
          engine: 'postgres',
          provenance: 'live_db',
          data: { host: 'pg-finanzas.corp.local', database_count: 1, status: 'green' },
        },
        {
          id: 'srv-ecom-mysql',
          type: 'server',
          label: 'ECOMMERCE-MY8',
          engine: 'mysql',
          provenance: 'live_db',
          data: { host: 'mysql-ecom-01.corp.local', database_count: 1, status: 'green' },
        },
        {
          id: 'srv-log-maria',
          type: 'server',
          label: 'LOGISTICA-MARIADB',
          engine: 'mariadb',
          provenance: 'live_db',
          data: { host: 'maria-logistica.corp.local', database_count: 1, status: 'green' },
        },
        {
          id: 'srv-legacy-sql',
          type: 'server',
          label: 'LEGACY-2012',
          engine: 'mssql',
          provenance: 'live_db',
          data: { host: 'sql-legacy-02.corp.local', database_count: 1, status: 'amber' },
        },
        {
          id: 'ext-sii-gateway',
          type: 'external',
          label: 'SII-GATEWAY (Linked)',
          engine: 'external',
          provenance: 'manual',
          data: { provider: 'ODBC / Linked Server' },
        },
      ]
      const edges: GraphEdge[] = [
        {
          id: 'e-erp-fin',
          source: 'srv-erp-sql',
          target: 'srv-fin-pg',
          label: 'postgres_fdw · conciliación',
          provenance: 'live_db',
          dashed: false,
          data: {},
        },
        {
          id: 'e-erp-legacy',
          source: 'srv-erp-sql',
          target: 'srv-legacy-sql',
          label: 'LINKED SERVER · histórico',
          provenance: 'live_db',
          dashed: false,
          data: {},
        },
        {
          id: 'e-erp-sii',
          source: 'srv-erp-sql',
          target: 'ext-sii-gateway',
          label: 'Integración tributaria (manual)',
          provenance: 'manual',
          dashed: true,
          data: {},
        },
        {
          id: 'e-ecom-maria',
          source: 'srv-ecom-mysql',
          target: 'srv-log-maria',
          label: 'FEDERATED · despachos',
          provenance: 'live_db',
          dashed: false,
          data: {},
        },
        {
          id: 'e-ecom-erp',
          source: 'srv-ecom-mysql',
          target: 'srv-erp-sql',
          label: 'Sincronización pedidos (manual)',
          provenance: 'manual',
          dashed: true,
          data: {},
        },
      ]
      return { level, nodes, edges }
    },
    async listAnnotations() {
      return DEMO_ANNOTATIONS.map((a) => ({ ...a }))
    },
    async listCatalogDependencies() {
      return DEMO_DEPENDENCIES.map((d) => ({ ...d }))
    },
    async listCatalogBookmarks() {
      return DEMO_BOOKMARKS.map((b) => ({ ...b, tags: [...b.tags] }))
    },
    async listSavedQueries() {
      return DEMO_SAVED_QUERIES.map((q) => ({ ...q, tags: [...q.tags] }))
    },
    async executeReadOnlyQuery(req) {
      return {
        columns: ['Estado', 'Cantidad', 'MontoTotal'],
        column_types: ['varchar(20)', 'int', 'decimal(18,2)'],
        rows: [
          ['CONCILIADA', 12840, 482910450.0],
          ['EMITIDA', 1945, 74120800.0],
          ['ANULADA', 112, 3980200.0],
        ],
        row_count: 3,
        truncated: false,
        max_rows: req.max_rows || 500,
        duration_ms: 28,
        database: req.database_name || 'ContabilidadDB',
      }
    },
    async listPresets() {
      return DEMO_PRESETS.map((p) => ({ ...p }))
    },
    async previewAIContext(req) {
      const hostLabel = req.redact_hosts ? '<SERVER_01>' : 'sql-erp-01.corp.local'
      const content = [
        '# TejonMap Context Package — Cierre Contable',
        '',
        `## Servidor: ERP-PROD-SQL (${hostLabel}) — SQL Server 2022`,
        '### Base de datos: ContabilidadDB',
        '',
        '#### Tabla `dbo.Facturas` (~1.42M filas)',
        '- `FacturaID` bigint PK NOT NULL',
        '- `ClienteID` int NOT NULL → `dbo.Clientes(ClienteID)`',
        '- `FolioSII` varchar(32) NOT NULL',
        '- `FechaEmision` date NOT NULL',
        '- `MontoTotal` decimal(18,2) NOT NULL',
        '- `Estado` varchar(20) NOT NULL (`EMITIDA|CONCILIADA|ANULADA`)',
        '> Nota humana: Tabla crítica de cierre contable. No ejecutar reportes pesados entre 23:00 y 01:00.',
        '',
        '#### Procedimiento `dbo.sp_CerrarPeriodoContable`',
        '- Firma: `dbo.sp_CerrarPeriodoContable(@Periodo char(6), @Usuario varchar(64))`',
        '- Lecturas: `dbo.Facturas`, `dbo.AsientosContables`',
      ].join('\n')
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
    async listWorkspaces() {
      return DEMO_WORKSPACES.map((w) => ({ ...w }))
    },
    async listSecurityAuditLog() {
      return { entries: DEMO_AUDIT_LOG, total: DEMO_AUDIT_LOG.length }
    },
    async verifySecurityAuditLog() {
      return {
        valid: true,
        total_entries: DEMO_AUDIT_LOG.length,
        first_broken_seq: 0,
        detail: `Cadena SHA-256 intacta (${DEMO_AUDIT_LOG.length} eventos)`,
      }
    },
    async searchLogbook(req) {
      return searchMockLogbook(logbookState(), req)
    },
    async getLogbookOverview(serverID, databaseID) {
      return buildMockLogbookOverview(logbookState(), serverID, databaseID)
    },
    async getUpdateSettings() {
      return {
        auto_check_updates: true,
        blocked_by_policy: false,
        current_version: '2.22.0',
        install_mode: 'installed',
        repo_url: 'https://github.com/MscottB/TejonMap/releases',
      }
    },
    async checkForUpdates() {
      return { ...DEMO_UPDATE_CHECK }
    },
    async getServerAccessGovernance(serverID: string): Promise<AccessGovernanceReport> {
      const srv = DEMO_SERVERS.find((s) => s.id === serverID) ?? DEMO_SERVERS[0]!
      const dbs = DEMO_DATABASES.filter((d) => d.server_id === srv.id)
      return {
        server_id: srv.id,
        server_name: srv.name,
        engine: srv.engine,
        visibility: {
          level: 'full',
          can_scan_principals: true,
          can_scan_permissions: true,
          can_scan_sessions: true,
          last_scanned_at: NOW,
          limitations: [],
          warnings: [],
        },
        summary: {
          total_accounts: DEMO_ACCESS_ACCOUNTS.length,
          system_principals: 0,
          admin_accounts: 1,
          write_accounts: 1,
          execute_accounts: 1,
          read_only_accounts: 1,
          disabled_accounts: 0,
          documented_accounts: 3,
          undocumented_accounts: 1,
        },
        databases: dbs.length > 0 ? dbs : DEMO_DATABASES.slice(0, 2),
        accounts: DEMO_ACCESS_ACCOUNTS,
      }
    },
    async getPrincipalAccessDetail(_serverID: string, principalID: string): Promise<PrincipalAccessDetail> {
      const account = DEMO_ACCESS_ACCOUNTS.find((a) => a.principal.id === principalID) ?? DEMO_ACCESS_ACCOUNTS[0]!
      return {
        account,
        inherited_roles: [
          {
            id: 'role-writer',
            server_id: 'srv-erp-sql',
            database_id: 'db-contabilidad',
            name: 'db_datawriter',
            principal_type: 'DATABASE_ROLE',
            is_disabled: false,
            is_superuser_or_sysadmin: false,
            metadata_json: '{}',
          },
        ],
        member_principals: [],
        database_access: [
          {
            database_id: 'db-contabilidad',
            database_name: 'ContabilidadDB',
            access_level: account.access_level,
            roles: account.inherited_roles,
            permission_count: account.permission_count,
            routine_count: account.routine_count,
            write_permission_count: account.access_level === 'write' ? 12 : 0,
            deny_count: 0,
          },
        ],
        routines: [
          {
            database_id: 'db-contabilidad',
            database_name: 'ContabilidadDB',
            routine_id: 'rtn-cerrar-mes',
            schema_name: 'dbo',
            routine_name: 'sp_CerrarPeriodoContable',
            routine_type: 'PROCEDURE',
            permission_name: 'EXECUTE',
            state: 'GRANT',
            association_kind: 'direct_permission',
          },
        ],
        objects: [
          {
            database_id: 'db-contabilidad',
            database_name: 'ContabilidadDB',
            scope_type: 'OBJECT',
            object_name: 'dbo.Facturas',
            object_type: 'TABLE',
            permission_name: 'SELECT, INSERT, UPDATE',
            state: 'GRANT',
            via_role: 'db_datawriter',
            is_write: true,
          },
          {
            database_id: 'db-contabilidad',
            database_name: 'ContabilidadDB',
            scope_type: 'OBJECT',
            object_name: 'dbo.Clientes',
            object_type: 'TABLE',
            permission_name: 'SELECT',
            state: 'GRANT',
            via_role: 'db_datareader',
            is_write: false,
          },
        ],
        sessions: [
          {
            id: 'sess-1',
            scan_run_id: 'run-1',
            server_id: 'srv-erp-sql',
            captured_at: NOW,
            database_name: 'ContabilidadDB',
            login_name: account.principal.name,
            client_host: 'APP-ERP-01',
            client_ip: '10.20.4.15',
            app_name: account.observed_apps[0] || 'ERP-API',
            session_count: account.active_session_count || 1,
          },
        ],
      }
    },
    async listDatabaseBaselines(filter?: BaselineFilter) {
      return DEMO_BASELINES.filter((b) => {
        if (filter?.server_id && b.server_id !== filter.server_id) return false
        if (filter?.category && b.category !== filter.category) return false
        if (filter?.search?.trim()) {
          const q = filter.search.trim().toLowerCase()
          if (!`${b.label} ${b.database_name} ${b.server_name}`.toLowerCase().includes(q)) return false
        }
        const day = (b.created_at || '').slice(0, 10)
        if (filter?.created_from && day < filter.created_from.slice(0, 10)) return false
        if (filter?.created_to && day > filter.created_to.slice(0, 10)) return false
        return true
      }).map((b) => ({ ...b, summary: { ...b.summary } }))
    },
    async getDatabaseBaseline(id: string): Promise<BaselineDetail> {
      const rec = DEMO_BASELINES.find((b) => b.id === id) ?? DEMO_BASELINES[0]!
      return {
        baseline: { ...rec },
        payload: {
          schema_version: 1,
          captured_at: rec.created_at,
          server_name: rec.server_name,
          engine: rec.engine,
          engine_version: 'Microsoft SQL Server 2022',
          database_name: rec.database_name,
          owner: 'dbo',
          collation: 'Modern_Spanish_CI_AS',
          size_mb: 14820,
          objects: [],
          foreign_keys: [],
          routines: [],
          permissions: [],
          role_memberships: [],
          annotations: [],
        },
      }
    },
    async compareDatabaseStates() {
      return DEMO_DIFF_REPORT
    },
    async formatDiffReport() {
      return '# TejonMap — Reporte de Cambios\n\n- Críticos: 2\n- Atención: 1\n- Informativos: 1\n'
    },
    async listApplications() {
      return DEMO_APPLICATIONS.map((a) => ({ ...a, tags: [...a.tags] }))
    },
    async getApplicationDetail(id: string): Promise<ApplicationDetailView> {
      const existing = DEMO_APP_DETAILS[id]
      if (existing) return existing
      const app = DEMO_APPLICATIONS.find((a) => a.id === id) ?? DEMO_APPLICATIONS[0]!
      return {
        application: app,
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
    async getApplicationCoverageMatrix(): Promise<ApplicationCoverageReport> {
      return DEMO_APP_COVERAGE
    },
    async suggestApplicationAssets(): Promise<ApplicationAssetSuggestion[]> {
      return DEMO_APP_SUGGESTIONS
    },
    async listApplicationsForAsset(_assetKind: string, assetKey: string): Promise<ApplicationRecord[]> {
      if (assetKey.includes('Facturas') || assetKey.includes('ContabilidadDB')) {
        return DEMO_APPLICATIONS.slice(0, 2)
      }
      return []
    },
  }
}

export function installCaptureDemo(): void {
  setApiOverride(createCaptureDemoApi())
}

export function applyCaptureQueryParams(): void {
  const params = new URLSearchParams(window.location.search)
  const appStore = useAppStore()
  const tab = params.get('tab') as NavTab | null
  const validTabs: NavTab[] = ['servers', 'map', 'explorer', 'access', 'applications', 'logbook', 'history', 'queries', 'context']
  if (tab && validTabs.includes(tab)) {
    appStore.setActiveTab(tab)
  }

  if (tab === 'context') {
    const basket = useContextBasketStore()
    basket.addObject('obj-facturas', 'ContabilidadDB · dbo.Facturas')
    basket.addObject('obj-clientes', 'ContabilidadDB · dbo.Clientes')
    basket.addRoutine('rtn-cerrar-mes', 'ContabilidadDB · dbo.sp_CerrarPeriodoContable')
  }

  const modal = params.get('modal')
  if (modal === 'bundle') {
    appStore.showBundleModal = true
  } else if (modal === 'updates') {
    appStore.showUpdateModal = true
  }
}
