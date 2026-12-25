package mssql

const sessionGuardrailsPrefix = "SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; "

const (
	queryServerVersion = sessionGuardrailsPrefix + `SELECT
	CAST(ISNULL(SERVERPROPERTY('ProductVersion'), '') AS NVARCHAR(128)) AS product_version,
	CAST(ISNULL(SERVERPROPERTY('Edition'), '') AS NVARCHAR(128)) AS edition,
	CAST(ISNULL(SUSER_SNAME(), '') AS NVARCHAR(128)) AS login_name`

	queryServerAudit = sessionGuardrailsPrefix + `SELECT
	ISNULL(IS_SRVROLEMEMBER('sysadmin'), 0) AS is_sysadmin,
	ISNULL(IS_SRVROLEMEMBER('serveradmin'), 0) AS is_serveradmin,
	ISNULL(IS_SRVROLEMEMBER('securityadmin'), 0) AS is_securityadmin,
	ISNULL(IS_SRVROLEMEMBER('dbcreator'), 0) AS is_dbcreator,
	ISNULL(IS_SRVROLEMEMBER('bulkadmin'), 0) AS is_bulkadmin,
	ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'VIEW SERVER STATE'), 0) AS has_view_server_state,
	ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'VIEW ANY DEFINITION'), 0) AS has_view_any_definition,
	ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'CONTROL SERVER'), 0) AS has_control_server,
	ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'ALTER ANY LOGIN'), 0) AS has_alter_any_login,
	ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'ALTER ANY DATABASE'), 0) AS has_alter_any_database,
	ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'IMPERSONATE ANY LOGIN'), 0) AS has_impersonate_any_login,
	CAST(
		CASE WHEN ISNULL(IS_SRVROLEMEMBER('processadmin'), 0) = 1 THEN 'processadmin,' ELSE '' END +
		CASE WHEN ISNULL(IS_SRVROLEMEMBER('setupadmin'), 0) = 1 THEN 'setupadmin,' ELSE '' END +
		CASE WHEN ISNULL(IS_SRVROLEMEMBER('diskadmin'), 0) = 1 THEN 'diskadmin,' ELSE '' END +
		CASE WHEN ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'ALTER SETTINGS'), 0) = 1 THEN 'ALTER SETTINGS,' ELSE '' END +
		CASE WHEN ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'SHUTDOWN'), 0) = 1 THEN 'SHUTDOWN,' ELSE '' END +
		CASE WHEN ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'ALTER ANY LINKED SERVER'), 0) = 1 THEN 'ALTER ANY LINKED SERVER,' ELSE '' END +
		CASE WHEN ISNULL(HAS_PERMS_BY_NAME(NULL, NULL, 'ALTER ANY CONNECTION'), 0) = 1 THEN 'ALTER ANY CONNECTION,' ELSE '' END
	AS NVARCHAR(400)) AS extra_elevated`

	queryDatabaseAudit = sessionGuardrailsPrefix + `SELECT
	ISNULL(IS_MEMBER('db_owner'), 0) AS is_db_owner,
	ISNULL(IS_MEMBER('db_datawriter'), 0) AS is_db_datawriter,
	ISNULL(IS_MEMBER('db_ddladmin'), 0) AS is_db_ddladmin,
	ISNULL(IS_MEMBER('db_securityadmin'), 0) AS is_db_securityadmin,
	ISNULL(IS_MEMBER('db_accessadmin'), 0) AS is_db_accessadmin,
	ISNULL(HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', 'VIEW DEFINITION'), 0) AS has_view_definition,
	ISNULL(HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', 'INSERT'), 0) AS has_insert,
	ISNULL(HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', 'UPDATE'), 0) AS has_update,
	ISNULL(HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', 'DELETE'), 0) AS has_delete,
	ISNULL(HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', 'ALTER'), 0) AS has_alter,
	ISNULL(HAS_PERMS_BY_NAME(DB_NAME(), 'DATABASE', 'CONTROL'), 0) AS has_control_db,
	CAST(CASE WHEN EXISTS (SELECT 1 FROM sys.schemas s WHERE s.name NOT IN ('sys','INFORMATION_SCHEMA','guest') AND s.schema_id < 16384 AND (ISNULL(HAS_PERMS_BY_NAME(QUOTENAME(s.name), 'SCHEMA', 'INSERT'), 0) = 1 OR ISNULL(HAS_PERMS_BY_NAME(QUOTENAME(s.name), 'SCHEMA', 'UPDATE'), 0) = 1 OR ISNULL(HAS_PERMS_BY_NAME(QUOTENAME(s.name), 'SCHEMA', 'DELETE'), 0) = 1 OR ISNULL(HAS_PERMS_BY_NAME(QUOTENAME(s.name), 'SCHEMA', 'ALTER'), 0) = 1 OR ISNULL(HAS_PERMS_BY_NAME(QUOTENAME(s.name), 'SCHEMA', 'CONTROL'), 0) = 1)) THEN 1 ELSE 0 END AS INT) AS has_schema_write,
	CAST(CASE WHEN EXISTS (SELECT 1 FROM sys.database_permissions dp WHERE dp.class = 1 AND dp.state IN ('G','W') AND dp.permission_name IN ('INSERT','UPDATE','DELETE','ALTER','CONTROL','TAKE OWNERSHIP') AND ISNULL(HAS_PERMS_BY_NAME(QUOTENAME(OBJECT_SCHEMA_NAME(dp.major_id)) + N'.' + QUOTENAME(OBJECT_NAME(dp.major_id)), 'OBJECT', dp.permission_name), 0) = 1) THEN 1 ELSE 0 END AS INT) AS has_object_write`

	queryDatabases = sessionGuardrailsPrefix + `SELECT
	ISNULL(d.name, '') AS name,
	ISNULL(d.state_desc, '') AS state_desc,
	CAST(CASE
		WHEN d.state_desc <> 'ONLINE' THEN 0
		WHEN ISNULL(d.user_access_desc, '') = 'SINGLE_USER' THEN 0
		WHEN ISNULL(HAS_DBACCESS(d.name), 0) = 1 THEN 1
		ELSE 0
	END AS BIT) AS accessible,
	ISNULL(SUSER_SNAME(d.owner_sid), '') AS owner,
	ISNULL(d.collation_name, '') AS collation,
	ISNULL(mf.size_mb, 0) AS size_mb,
	CAST(ISNULL(d.compatibility_level, 0) AS INT) AS compatibility_level,
	ISNULL(d.recovery_model_desc, '') AS recovery_model_desc,
	ISNULL(d.user_access_desc, '') AS user_access_desc,
	CAST(ISNULL(d.is_auto_close_on, 0) AS BIT) AS is_auto_close_on
FROM sys.databases d
LEFT JOIN (
	SELECT database_id, SUM(CAST(size AS FLOAT)) * 8.0 / 1024.0 AS size_mb
	FROM sys.master_files
	GROUP BY database_id
) mf ON mf.database_id = d.database_id
ORDER BY d.name
OPTION (MAXDOP 1)`

	queryServerPrincipals = sessionGuardrailsPrefix + `SELECT
	sp.principal_id,
	ISNULL(sp.name, '') AS name,
	ISNULL(sp.type_desc, '') AS type_desc,
	CAST(ISNULL(sp.is_disabled, 0) AS BIT) AS is_disabled,
	CAST(ISNULL(IS_SRVROLEMEMBER('sysadmin', sp.name), 0) AS BIT) AS is_sysadmin,
	ISNULL(CONVERT(VARCHAR(200), sp.sid, 1), '') AS sid_hex
FROM sys.server_principals sp
WHERE sp.type IN ('S', 'U', 'G', 'R', 'E', 'X')
ORDER BY sp.principal_id
OPTION (MAXDOP 1)`

	queryServerRoleMembers = sessionGuardrailsPrefix + `SELECT
	srm.member_principal_id,
	srm.role_principal_id
FROM sys.server_role_members srm
OPTION (MAXDOP 1)`

	queryServerPermissions = sessionGuardrailsPrefix + `SELECT
	sp.grantee_principal_id,
	ISNULL(sp.class_desc, '') AS class_desc,
	CASE sp.class_desc
		WHEN 'ENDPOINT' THEN COALESCE((SELECT e.name FROM sys.endpoints e WHERE e.endpoint_id = sp.major_id), CAST(sp.major_id AS NVARCHAR(32)))
		WHEN 'SERVER_PRINCIPAL' THEN COALESCE(SUSER_NAME(sp.major_id), CAST(sp.major_id AS NVARCHAR(32)))
		ELSE ISNULL(OBJECT_NAME(sp.major_id), '')
	END AS object_name,
	ISNULL(sp.permission_name, '') AS permission_name,
	ISNULL(sp.state_desc, '') AS state_desc
FROM sys.server_permissions sp
OPTION (MAXDOP 1)`

	queryLinkedServers = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS name,
	ISNULL(s.product, '') AS product,
	ISNULL(s.provider, '') AS provider,
	ISNULL(s.data_source, '') AS data_source,
	ISNULL(s.catalog, '') AS catalog,
	CAST(ISNULL(s.is_data_access_enabled, 0) AS BIT) AS is_data_access_enabled,
	CAST(ISNULL(s.is_rpc_out_enabled, 0) AS BIT) AS is_rpc_out_enabled
FROM sys.servers s
WHERE s.is_linked = 1 OR s.server_id > 0
ORDER BY s.name
OPTION (MAXDOP 1)`

	querySessions = sessionGuardrailsPrefix + `SELECT
	ISNULL(DB_NAME(p.dbid), '') AS database_name,
	ISNULL(s.login_name, '') AS login_name,
	ISNULL(s.host_name, '') AS client_host,
	ISNULL(c.client_net_address, '') AS client_ip,
	ISNULL(s.program_name, '') AS app_name,
	COUNT(*) AS session_count
FROM sys.dm_exec_sessions s
LEFT JOIN (
	SELECT session_id, MAX(client_net_address) AS client_net_address
	FROM sys.dm_exec_connections
	GROUP BY session_id
) c ON c.session_id = s.session_id
LEFT JOIN (
	SELECT spid, MAX(dbid) AS dbid
	FROM sys.sysprocesses
	GROUP BY spid
) p ON p.spid = s.session_id
WHERE s.is_user_process = 1
GROUP BY DB_NAME(p.dbid), s.login_name, s.host_name, c.client_net_address, s.program_name
OPTION (MAXDOP 1)`

	queryAgentJobSteps = sessionGuardrailsPrefix + `SELECT
	CAST(j.job_id AS NVARCHAR(64)) AS job_id,
	ISNULL(j.name, '') AS job_name,
	CAST(ISNULL(j.enabled, 0) AS BIT) AS enabled,
	s.step_id,
	ISNULL(s.step_name, '') AS step_name,
	ISNULL(s.subsystem, '') AS subsystem,
	ISNULL(s.database_name, '') AS database_name,
	ISNULL(s.command, '') AS command
FROM msdb.dbo.sysjobsteps s
INNER JOIN msdb.dbo.sysjobs j ON j.job_id = s.job_id
ORDER BY j.name, s.step_id
OPTION (MAXDOP 1)`

	// Counts cover only the time each plan has been cached (reset on restart or eviction).
	queryRoutineExecStats = sessionGuardrailsPrefix + `SELECT TOP (5000)
	ISNULL(DB_NAME(ps.database_id), '') AS database_name,
	ISNULL(OBJECT_SCHEMA_NAME(ps.object_id, ps.database_id), '') AS schema_name,
	ISNULL(OBJECT_NAME(ps.object_id, ps.database_id), '') AS routine_name,
	CAST(SUM(ps.execution_count) AS BIGINT) AS run_count,
	CAST(DATEDIFF(SECOND, MIN(ps.cached_time), GETDATE()) AS BIGINT) AS window_seconds,
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(MAX(ps.last_execution_time) AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS last_run_at
FROM sys.dm_exec_procedure_stats ps
WHERE ps.database_id > 4 AND ps.database_id < 32767
GROUP BY ps.database_id, ps.object_id
ORDER BY SUM(ps.execution_count) DESC
OPTION (MAXDOP 1)`

	// step_id = 0 rows are whole-job outcomes; run_status 0 = failed. History is whatever Agent retains.
	queryAgentJobHistory = sessionGuardrailsPrefix + `SELECT
	CAST(j.job_id AS NVARCHAR(64)) AS job_id,
	ISNULL(j.name, '') AS job_name,
	CAST(ISNULL(j.enabled, 0) AS BIT) AS enabled,
	CAST(ISNULL(h.run_count, 0) AS BIGINT) AS run_count,
	CAST(ISNULL(h.fail_count, 0) AS BIGINT) AS fail_count,
	CAST(ISNULL(h.window_seconds, 0) AS BIGINT) AS window_seconds,
	ISNULL(h.last_run_at, '') AS last_run_at,
	ISNULL(h.last_failed_at, '') AS last_failed_at,
	CAST(ISNULL(ls.run_status, -1) AS INT) AS last_status,
	ISNULL(lf.step_name, '') AS failed_step,
	ISNULL(LEFT(lf.message, 600), '') AS last_error
FROM msdb.dbo.sysjobs j
LEFT JOIN (
	SELECT x.job_id,
		COUNT(*) AS run_count,
		SUM(CASE WHEN x.run_status = 0 THEN 1 ELSE 0 END) AS fail_count,
		DATEDIFF(SECOND, MIN(x.run_at), GETDATE()) AS window_seconds,
		CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(MAX(x.run_at) AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127) AS last_run_at,
		CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(MAX(CASE WHEN x.run_status = 0 THEN x.run_at END) AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127) AS last_failed_at
	FROM (
		SELECT jh.job_id, jh.run_status,
			DATEADD(SECOND, (jh.run_time / 10000) * 3600 + ((jh.run_time / 100) % 100) * 60 + (jh.run_time % 100),
				CONVERT(DATETIME, CAST(jh.run_date AS CHAR(8)), 112)) AS run_at
		FROM msdb.dbo.sysjobhistory jh
		WHERE jh.step_id = 0 AND jh.run_date > 0
	) x
	GROUP BY x.job_id
) h ON h.job_id = j.job_id
OUTER APPLY (
	SELECT TOP (1) jh.run_status FROM msdb.dbo.sysjobhistory jh
	WHERE jh.job_id = j.job_id AND jh.step_id = 0 ORDER BY jh.instance_id DESC
) ls
OUTER APPLY (
	SELECT TOP (1) jh.step_name, jh.message FROM msdb.dbo.sysjobhistory jh
	WHERE jh.job_id = j.job_id AND jh.step_id > 0 AND jh.run_status = 0 ORDER BY jh.instance_id DESC
) lf
ORDER BY j.name
OPTION (MAXDOP 1)`

	queryDBSchemaFingerprint = sessionGuardrailsPrefix + `SELECT
	COUNT(*) AS object_count,
	ISNULL(CONVERT(VARCHAR(30), MAX(o.modify_date), 126), '') AS max_modify_date
FROM sys.objects o
WHERE o.is_ms_shipped = 0
  AND o.type IN ('U', 'V', 'SN', 'P', 'FN', 'IF', 'TF', 'TR')
OPTION (MAXDOP 1)`

	queryDBObjects = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS schema_name,
	ISNULL(o.name, '') AS name,
	ISNULL(RTRIM(o.type), '') AS type_code,
	ISNULL(p.row_estimate, 0) AS row_estimate,
	ISNULL(CAST(ep.value AS NVARCHAR(MAX)), '') AS description,
	CAST(CASE WHEN RTRIM(o.type) = 'V' AND sm.definition IS NULL THEN 1 ELSE 0 END AS BIT) AS is_encrypted,
	CASE WHEN RTRIM(o.type) = 'V' THEN ISNULL(sm.definition, '') ELSE '' END AS view_def
FROM sys.objects o
INNER JOIN sys.schemas s ON s.schema_id = o.schema_id
LEFT JOIN (
	SELECT object_id, SUM(CASE WHEN index_id IN (0, 1) THEN rows ELSE 0 END) AS row_estimate
	FROM sys.partitions
	GROUP BY object_id
) p ON p.object_id = o.object_id
LEFT JOIN sys.sql_modules sm ON sm.object_id = o.object_id
LEFT JOIN sys.extended_properties ep ON ep.major_id = o.object_id AND ep.minor_id = 0 AND ep.class = 1 AND ep.name = N'MS_Description'
WHERE o.type IN ('U', 'V', 'SN') AND o.is_ms_shipped = 0
ORDER BY s.name, o.name
OPTION (MAXDOP 1)`

	queryDBColumns = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS schema_name,
	ISNULL(o.name, '') AS table_name,
	c.column_id AS ordinal_pos,
	ISNULL(c.name, '') AS column_name,
	ISNULL(t.name, '') AS data_type,
	CAST(ISNULL(c.max_length, 0) AS INT) AS max_length,
	CAST(ISNULL(c.precision, 0) AS INT) AS precision,
	CAST(ISNULL(c.scale, 0) AS INT) AS scale,
	CAST(ISNULL(c.is_nullable, 1) AS BIT) AS is_nullable,
	CAST(CASE WHEN pk.column_id IS NOT NULL THEN 1 ELSE 0 END AS BIT) AS is_pk,
	ISNULL(dc.definition, '') AS default_expr,
	ISNULL(CAST(ep.value AS NVARCHAR(MAX)), '') AS description
FROM sys.columns c
INNER JOIN sys.objects o ON o.object_id = c.object_id
INNER JOIN sys.schemas s ON s.schema_id = o.schema_id
LEFT JOIN sys.types t ON t.user_type_id = c.user_type_id
LEFT JOIN (
	SELECT DISTINCT ic.object_id, ic.column_id
	FROM sys.index_columns ic
	INNER JOIN sys.indexes i ON i.object_id = ic.object_id AND i.index_id = ic.index_id
	WHERE i.is_primary_key = 1
) pk ON pk.object_id = c.object_id AND pk.column_id = c.column_id
LEFT JOIN sys.default_constraints dc ON dc.parent_object_id = c.object_id AND dc.parent_column_id = c.column_id
LEFT JOIN sys.extended_properties ep ON ep.major_id = c.object_id AND ep.minor_id = c.column_id AND ep.class = 1 AND ep.name = N'MS_Description'
WHERE o.type IN ('U', 'V') AND o.is_ms_shipped = 0
ORDER BY s.name, o.name, c.column_id
OPTION (MAXDOP 1)`

	queryDBCheckConstraints = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS schema_name,
	ISNULL(o.name, '') AS table_name,
	ISNULL(COL_NAME(cc.parent_object_id, cc.parent_column_id), '') AS column_name,
	ISNULL(cc.name, '') AS constraint_name,
	ISNULL(cc.definition, '') AS definition
FROM sys.check_constraints cc
INNER JOIN sys.objects o ON o.object_id = cc.parent_object_id
INNER JOIN sys.schemas s ON s.schema_id = o.schema_id
WHERE o.is_ms_shipped = 0
ORDER BY s.name, o.name, cc.name
OPTION (MAXDOP 1)`

	queryDBForeignKeys = sessionGuardrailsPrefix + `SELECT
	ISNULL(fk.name, '') AS constraint_name,
	ISNULL(ss.name, '') AS src_schema,
	ISNULL(so.name, '') AS src_table,
	ISNULL(sc.name, '') AS src_column,
	ISNULL(ds.name, '') AS dst_schema,
	ISNULL(dto.name, '') AS dst_table,
	ISNULL(dc.name, '') AS dst_column
FROM sys.foreign_keys fk
INNER JOIN sys.foreign_key_columns fkc ON fkc.constraint_object_id = fk.object_id
INNER JOIN sys.objects so ON so.object_id = fkc.parent_object_id
INNER JOIN sys.schemas ss ON ss.schema_id = so.schema_id
INNER JOIN sys.columns sc ON sc.object_id = fkc.parent_object_id AND sc.column_id = fkc.parent_column_id
INNER JOIN sys.objects dto ON dto.object_id = fkc.referenced_object_id
INNER JOIN sys.schemas ds ON ds.schema_id = dto.schema_id
INNER JOIN sys.columns dc ON dc.object_id = fkc.referenced_object_id AND dc.column_id = fkc.referenced_column_id
WHERE fk.is_ms_shipped = 0
  AND so.is_ms_shipped = 0
  AND dto.is_ms_shipped = 0
ORDER BY fk.name, fkc.constraint_column_id
OPTION (MAXDOP 1)`

	queryDBRoutines = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS schema_name,
	ISNULL(o.name, '') AS name,
	ISNULL(RTRIM(o.type), '') AS type_code,
	sm.definition,
	ISNULL(CAST(ep.value AS NVARCHAR(MAX)), '') AS description,
	ISNULL(ps.name, '') AS parent_schema,
	ISNULL(po.name, '') AS parent_table,
	CAST(ISNULL(tr.is_instead_of_trigger, 0) AS BIT) AS is_instead_of,
	ISNULL(tev.has_ins, 0) AS has_ins,
	ISNULL(tev.has_upd, 0) AS has_upd,
	ISNULL(tev.has_del, 0) AS has_del
FROM sys.sql_modules sm
INNER JOIN sys.objects o ON o.object_id = sm.object_id
INNER JOIN sys.schemas s ON s.schema_id = o.schema_id
LEFT JOIN sys.objects po ON po.object_id = o.parent_object_id AND o.type = 'TR'
LEFT JOIN sys.schemas ps ON ps.schema_id = po.schema_id
LEFT JOIN sys.triggers tr ON tr.object_id = o.object_id
LEFT JOIN (
	SELECT
		object_id,
		MAX(CASE WHEN type_desc = 'INSERT' THEN 1 ELSE 0 END) AS has_ins,
		MAX(CASE WHEN type_desc = 'UPDATE' THEN 1 ELSE 0 END) AS has_upd,
		MAX(CASE WHEN type_desc = 'DELETE' THEN 1 ELSE 0 END) AS has_del
	FROM sys.trigger_events
	GROUP BY object_id
) tev ON tev.object_id = o.object_id
LEFT JOIN sys.extended_properties ep ON ep.major_id = o.object_id AND ep.minor_id = 0 AND ep.class = 1 AND ep.name = N'MS_Description'
WHERE o.type IN ('P', 'FN', 'IF', 'TF', 'TR') AND o.is_ms_shipped = 0
ORDER BY s.name, o.name
OPTION (MAXDOP 1)`

	queryDBParameters = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS schema_name,
	ISNULL(o.name, '') AS routine_name,
	ISNULL(p.name, '') AS param_name,
	ISNULL(t.name, '') AS data_type,
	CAST(ISNULL(p.max_length, 0) AS INT) AS max_length,
	CAST(ISNULL(p.precision, 0) AS INT) AS precision,
	CAST(ISNULL(p.scale, 0) AS INT) AS scale,
	CAST(ISNULL(p.is_output, 0) AS BIT) AS is_output
FROM sys.parameters p
INNER JOIN sys.objects o ON o.object_id = p.object_id
INNER JOIN sys.schemas s ON s.schema_id = o.schema_id
LEFT JOIN sys.types t ON t.user_type_id = p.user_type_id
WHERE o.type IN ('P', 'FN', 'IF', 'TF') AND o.is_ms_shipped = 0
ORDER BY s.name, o.name, p.parameter_id
OPTION (MAXDOP 1)`

	queryDBSynonyms = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS schema_name,
	ISNULL(syn.name, '') AS name,
	ISNULL(syn.base_object_name, '') AS base_object_name
FROM sys.synonyms syn
INNER JOIN sys.schemas s ON s.schema_id = syn.schema_id
WHERE syn.is_ms_shipped = 0
ORDER BY s.name, syn.name
OPTION (MAXDOP 1)`

	queryDBPrincipals = sessionGuardrailsPrefix + `SELECT
	dp.principal_id,
	ISNULL(dp.name, '') AS name,
	ISNULL(dp.type_desc, '') AS type_desc,
	ISNULL(CONVERT(VARCHAR(200), dp.sid, 1), '') AS sid_hex
FROM sys.database_principals dp
WHERE dp.type IN ('S', 'U', 'G', 'R', 'A', 'E', 'X')
ORDER BY dp.principal_id
OPTION (MAXDOP 1)`

	queryDBRoleMembers = sessionGuardrailsPrefix + `SELECT
	drm.member_principal_id,
	drm.role_principal_id
FROM sys.database_role_members drm
OPTION (MAXDOP 1)`

	queryDBPermissions = sessionGuardrailsPrefix + `SELECT
	dp.grantee_principal_id,
	CASE
		WHEN dp.class_desc = 'OBJECT_OR_COLUMN' AND dp.minor_id > 0 THEN N'COLUMN'
		ELSE ISNULL(dp.class_desc, '')
	END AS class_desc,
	CASE dp.class_desc
		WHEN 'DATABASE' THEN N''
		WHEN 'SCHEMA' THEN COALESCE(sc.name, CAST(dp.major_id AS NVARCHAR(32)))
		WHEN 'DATABASE_PRINCIPAL' THEN COALESCE(pr.name, CAST(dp.major_id AS NVARCHAR(32)))
		WHEN 'TYPE' THEN COALESCE(ty.name, CAST(dp.major_id AS NVARCHAR(32)))
		WHEN 'OBJECT_OR_COLUMN' THEN COALESCE(
			CASE
				WHEN os.name IS NOT NULL AND o.name IS NOT NULL
				THEN os.name + N'.' + o.name
				ELSE o.name
			END, N'') +
			CASE
				WHEN dp.minor_id > 0
				THEN N'.' + COALESCE(c.name, N'#' + CAST(dp.minor_id AS NVARCHAR(32)))
				ELSE N''
			END
		ELSE CASE WHEN dp.major_id > 0 THEN CAST(dp.major_id AS NVARCHAR(32)) ELSE N'' END
	END AS object_name,
	ISNULL(dp.permission_name, '') AS permission_name,
	ISNULL(dp.state_desc, '') AS state_desc
FROM sys.database_permissions dp
LEFT JOIN sys.all_objects o ON dp.class = 1 AND o.object_id = dp.major_id
LEFT JOIN sys.schemas os ON os.schema_id = o.schema_id
LEFT JOIN sys.all_columns c ON dp.class = 1 AND dp.minor_id > 0 AND c.object_id = dp.major_id AND c.column_id = dp.minor_id
LEFT JOIN sys.schemas sc ON dp.class = 3 AND sc.schema_id = dp.major_id
LEFT JOIN sys.database_principals pr ON dp.class = 4 AND pr.principal_id = dp.major_id
LEFT JOIN sys.types ty ON dp.class = 6 AND ty.user_type_id = dp.major_id
UNION ALL
SELECT
	s.principal_id AS grantee_principal_id,
	N'SCHEMA' AS class_desc,
	ISNULL(s.name, '') AS object_name,
	N'CONTROL' AS permission_name,
	N'GRANT' AS state_desc
FROM sys.schemas s
WHERE s.schema_id < 16384
  AND s.name NOT IN (N'sys', N'INFORMATION_SCHEMA', N'guest')
  AND s.principal_id NOT IN (0, 1, 2, 3, 4)
UNION ALL
SELECT
	o.principal_id AS grantee_principal_id,
	N'OBJECT_OR_COLUMN' AS class_desc,
	ISNULL(os.name + N'.' + o.name, '') AS object_name,
	N'CONTROL' AS permission_name,
	N'GRANT' AS state_desc
FROM sys.objects o
INNER JOIN sys.schemas os ON os.schema_id = o.schema_id
WHERE o.is_ms_shipped = 0
  AND o.principal_id IS NOT NULL
  AND o.principal_id NOT IN (0, 1, 2, 3, 4)
  AND o.type IN ('U', 'V', 'P', 'FN', 'IF', 'TF', 'SN', 'SO')
OPTION (MAXDOP 1)`

	queryServerStartTime = sessionGuardrailsPrefix + `SELECT
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(sqlserver_start_time AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS server_started_at
FROM sys.dm_os_sys_info
OPTION (MAXDOP 1)`

	queryDBCreateDates = sessionGuardrailsPrefix + `SELECT
	ISNULL(d.name, '') AS database_name,
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(d.create_date AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS created_at
FROM sys.databases d
WHERE d.database_id > 4
ORDER BY d.name
OPTION (MAXDOP 1)`

	queryIndexUsageByDB = sessionGuardrailsPrefix + `SELECT
	ISNULL(DB_NAME(u.database_id), '') AS database_name,
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(MAX(v.last_read) AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS last_read_at,
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(MAX(u.last_user_update) AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS last_write_at,
	CAST(SUM(CAST(ISNULL(u.user_seeks, 0) + ISNULL(u.user_scans, 0) + ISNULL(u.user_lookups, 0) AS BIGINT)) AS BIGINT) AS read_ops,
	CAST(SUM(CAST(ISNULL(u.user_updates, 0) AS BIGINT)) AS BIGINT) AS write_ops
FROM sys.dm_db_index_usage_stats u
CROSS APPLY (
	SELECT MAX(dt) AS last_read
	FROM (VALUES (u.last_user_seek), (u.last_user_scan), (u.last_user_lookup)) AS d(dt)
) v
WHERE u.database_id > 4 AND u.database_id < 32767
GROUP BY u.database_id
OPTION (MAXDOP 1)`

	queryIndexUsageByTable = sessionGuardrailsPrefix + `SELECT TOP (8001)
	ISNULL(DB_NAME(u.database_id), '') AS database_name,
	ISNULL(OBJECT_SCHEMA_NAME(u.object_id, u.database_id), '') AS schema_name,
	ISNULL(OBJECT_NAME(u.object_id, u.database_id), '') AS object_name,
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(MAX(v.last_read) AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS last_read_at,
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(MAX(u.last_user_update) AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS last_write_at,
	CAST(SUM(CAST(ISNULL(u.user_seeks, 0) + ISNULL(u.user_scans, 0) + ISNULL(u.user_lookups, 0) AS BIGINT)) AS BIGINT) AS read_ops,
	CAST(SUM(CAST(ISNULL(u.user_updates, 0) AS BIGINT)) AS BIGINT) AS write_ops
FROM sys.dm_db_index_usage_stats u
CROSS APPLY (
	SELECT MAX(dt) AS last_read
	FROM (VALUES (u.last_user_seek), (u.last_user_scan), (u.last_user_lookup)) AS d(dt)
) v
WHERE u.database_id > 4 AND u.database_id < 32767
GROUP BY u.database_id, u.object_id
ORDER BY MAX(COALESCE(u.last_user_update, v.last_read)) DESC
OPTION (MAXDOP 1)`

	queryDBTableDDLDates = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS schema_name,
	ISNULL(o.name, '') AS object_name,
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(o.create_date AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS created_at,
	ISNULL(CONVERT(VARCHAR(33), TODATETIMEOFFSET(CAST(o.modify_date AS DATETIME2(0)), DATEPART(TZOFFSET, SYSDATETIMEOFFSET())), 127), '') AS ddl_modified_at
FROM sys.objects o
INNER JOIN sys.schemas s ON s.schema_id = o.schema_id
WHERE o.type IN ('U', 'V') AND o.is_ms_shipped = 0
ORDER BY s.name, o.name
OPTION (MAXDOP 1)`

	queryDatabaseFileSizes = sessionGuardrailsPrefix + `SELECT
	ISNULL(d.name, '') AS name,
	ISNULL(SUM(CASE WHEN mf.type = 1 THEN 0.0 ELSE CAST(mf.size AS FLOAT) END), 0.0) * 8.0 / 1024.0 AS data_mb,
	ISNULL(SUM(CASE WHEN mf.type = 1 THEN CAST(mf.size AS FLOAT) ELSE 0.0 END), 0.0) * 8.0 / 1024.0 AS log_mb
FROM sys.databases d
INNER JOIN sys.master_files mf ON mf.database_id = d.database_id
GROUP BY d.name
OPTION (MAXDOP 1)`

	queryDBFileSizes = sessionGuardrailsPrefix + `SELECT
	ISNULL(SUM(CASE WHEN type = 1 THEN 0.0 ELSE CAST(size AS FLOAT) END), 0.0) * 8.0 / 1024.0 AS alloc_data_mb,
	ISNULL(SUM(CASE WHEN type = 1 THEN 0.0 ELSE CAST(ISNULL(FILEPROPERTY(name, 'SpaceUsed'), size) AS FLOAT) END), 0.0) * 8.0 / 1024.0 AS used_data_mb,
	ISNULL(SUM(CASE WHEN type = 1 THEN CAST(size AS FLOAT) ELSE 0.0 END), 0.0) * 8.0 / 1024.0 AS log_mb
FROM sys.database_files
OPTION (MAXDOP 1)`

	queryDBObjectSizes = sessionGuardrailsPrefix + `SELECT
	ISNULL(s.name, '') AS schema_name,
	ISNULL(t.name, '') AS table_name,
	ISNULL(SUM(CASE WHEN p.index_id IN (0, 1) AND a.type = 1 THEN CAST(a.used_pages AS FLOAT) ELSE 0.0 END), 0.0) * 8.0 / 1024.0 AS data_mb,
	ISNULL(SUM(CASE WHEN p.index_id > 1 AND a.type = 1 THEN CAST(a.used_pages AS FLOAT) ELSE 0.0 END), 0.0) * 8.0 / 1024.0 AS index_mb,
	ISNULL(SUM(CASE WHEN a.type IN (2, 3) THEN CAST(a.used_pages AS FLOAT) ELSE 0.0 END), 0.0) * 8.0 / 1024.0 AS lob_mb,
	ISNULL(SUM(CAST(a.total_pages AS FLOAT)), 0.0) * 8.0 / 1024.0 AS total_mb
FROM sys.objects t
INNER JOIN sys.schemas s ON s.schema_id = t.schema_id
INNER JOIN sys.partitions p ON p.object_id = t.object_id
INNER JOIN sys.allocation_units a ON (a.type IN (1, 3) AND a.container_id = p.hobt_id) OR (a.type = 2 AND a.container_id = p.partition_id)
WHERE t.type IN ('U', 'V') AND t.is_ms_shipped = 0
GROUP BY s.name, t.name
OPTION (MAXDOP 1)`
)

func allCatalogQueries() map[string]string {
	return map[string]string{
		"server_version":       queryServerVersion,
		"server_audit":         queryServerAudit,
		"database_audit":       queryDatabaseAudit,
		"databases":            queryDatabases,
		"server_principals":    queryServerPrincipals,
		"server_role_members":  queryServerRoleMembers,
		"server_permissions":   queryServerPermissions,
		"linked_servers":       queryLinkedServers,
		"sessions":             querySessions,
		"agent_job_steps":      queryAgentJobSteps,
		"routine_exec_stats":   queryRoutineExecStats,
		"agent_job_history":    queryAgentJobHistory,
		"db_schema_fingerprint": queryDBSchemaFingerprint,
		"db_objects":           queryDBObjects,
		"db_columns":           queryDBColumns,
		"db_check_constraints": queryDBCheckConstraints,
		"db_foreign_keys":      queryDBForeignKeys,
		"db_routines":          queryDBRoutines,
		"db_parameters":        queryDBParameters,
		"db_synonyms":          queryDBSynonyms,
		"db_principals":        queryDBPrincipals,
		"db_role_members":      queryDBRoleMembers,
		"db_permissions":       queryDBPermissions,
		"server_start_time":    queryServerStartTime,
		"db_create_dates":      queryDBCreateDates,
		"index_usage_by_db":    queryIndexUsageByDB,
		"index_usage_by_table": queryIndexUsageByTable,
		"db_table_ddl_dates":   queryDBTableDDLDates,
		"database_file_sizes":  queryDatabaseFileSizes,
		"db_file_sizes":        queryDBFileSizes,
		"db_object_sizes":      queryDBObjectSizes,
	}
}
