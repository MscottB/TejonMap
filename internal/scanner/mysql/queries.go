package mysql

const (
	queryServerVersion = `SELECT VERSION(), COALESCE(@@version_comment, ''), CURRENT_USER()`

	queryShowGrants = `SHOW GRANTS`

	queryDBExists = `SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = ?`

	queryDatabasesLowImpact = `
SELECT
	SCHEMA_NAME,
	COALESCE(DEFAULT_COLLATION_NAME, ''),
	COALESCE(DEFAULT_CHARACTER_SET_NAME, ''),
	0
FROM information_schema.SCHEMATA
ORDER BY SCHEMA_NAME`

	queryDatabaseSizes = `
SELECT
	TABLE_SCHEMA,
	COALESCE(ROUND(SUM(DATA_LENGTH + INDEX_LENGTH) / 1048576.0, 2), 0)
FROM information_schema.TABLES
WHERE TABLE_SCHEMA NOT IN ('information_schema', 'performance_schema', 'mysql', 'sys')
GROUP BY TABLE_SCHEMA
LIMIT 500`

	querySessions = `
SELECT
	ID,
	COALESCE(USER, ''),
	COALESCE(HOST, ''),
	COALESCE(DB, ''),
	COALESCE(COMMAND, ''),
	COALESCE(STATE, '')
FROM information_schema.PROCESSLIST
WHERE ID <> CONNECTION_ID()`

	queryDBSchemaFingerprint = `
SELECT
	(SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA = ?) AS obj_count,
	(SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = ?) AS col_count,
	(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ?) AS rt_count,
	(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = ?) AS trig_count,
	COALESCE((SELECT CAST(MAX(COALESCE(UPDATE_TIME, CREATE_TIME)) AS CHAR) FROM information_schema.TABLES WHERE TABLE_SCHEMA = ?), '') AS max_tbl_ts,
	COALESCE((SELECT CAST(MAX(LAST_ALTERED) AS CHAR) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ?), '') AS max_rt_ts,
	(SELECT COUNT(*) FROM information_schema.VIEWS WHERE TABLE_SCHEMA = ?) AS view_count,
	COALESCE((SELECT BIT_XOR(CRC32(CONCAT(TABLE_NAME, ':', COALESCE(VIEW_DEFINITION, '')))) FROM information_schema.VIEWS WHERE TABLE_SCHEMA = ?), 0) AS view_crc,
	COALESCE((SELECT CAST(MAX(CREATED) AS CHAR) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = ?), '') AS max_trig_ts,
	COALESCE((SELECT BIT_XOR(CRC32(CONCAT(TRIGGER_NAME, ':', COALESCE(ACTION_STATEMENT, '')))) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = ?), 0) AS trig_crc`

	queryDBPermFingerprintMySQL = `
SELECT
	(SELECT COUNT(*) FROM mysql.tables_priv WHERE Db = ?) AS tp_cnt,
	COALESCE((SELECT BIT_XOR(CRC32(CONCAT(Host, '|', User, '|', Table_name, '|', COALESCE(CAST(Table_priv AS CHAR), '')))) FROM mysql.tables_priv WHERE Db = ?), 0) AS tp_crc,
	(SELECT COUNT(*) FROM mysql.procs_priv WHERE Db = ?) AS pp_cnt,
	(SELECT COUNT(*) FROM mysql.columns_priv WHERE Db = ?) AS cp_cnt`

	queryDBPermFingerprintInfoSchema = `
SELECT
	(SELECT COUNT(*) FROM information_schema.TABLE_PRIVILEGES WHERE TABLE_SCHEMA = ?) AS tp_cnt,
	(SELECT COUNT(*) FROM information_schema.COLUMN_PRIVILEGES WHERE TABLE_SCHEMA = ?) AS cp_cnt`

	queryDBObjects = `
SELECT
	t.TABLE_NAME,
	COALESCE(t.TABLE_TYPE, 'BASE TABLE'),
	COALESCE(t.ENGINE, ''),
	COALESCE(t.TABLE_ROWS, 0),
	COALESCE(t.TABLE_COMMENT, ''),
	COALESCE(t.CREATE_OPTIONS, ''),
	COALESCE(v.VIEW_DEFINITION, '')
FROM information_schema.TABLES t
LEFT JOIN information_schema.VIEWS v
	ON v.TABLE_SCHEMA = t.TABLE_SCHEMA
	AND v.TABLE_NAME = t.TABLE_NAME
WHERE t.TABLE_SCHEMA = ?
ORDER BY t.TABLE_NAME`

	queryDBPartitions = `
SELECT
	TABLE_NAME,
	PARTITION_NAME,
	COALESCE(TABLE_ROWS, 0),
	COALESCE(PARTITION_COMMENT, '')
FROM information_schema.PARTITIONS
WHERE TABLE_SCHEMA = ?
	AND PARTITION_NAME IS NOT NULL
ORDER BY TABLE_NAME, PARTITION_ORDINAL_POSITION`

	queryDBColumns = `
SELECT
	TABLE_NAME,
	ORDINAL_POSITION,
	COLUMN_NAME,
	COALESCE(COLUMN_TYPE, DATA_TYPE, ''),
	(IS_NULLABLE = 'YES'),
	(COLUMN_KEY = 'PRI'),
	COALESCE(COLUMN_DEFAULT, ''),
	COALESCE(EXTRA, ''),
	COALESCE(COLUMN_COMMENT, '')
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = ?
ORDER BY TABLE_NAME, ORDINAL_POSITION`

	queryDBForeignKeys = `
SELECT
	kcu.CONSTRAINT_NAME,
	kcu.TABLE_NAME,
	kcu.COLUMN_NAME,
	COALESCE(kcu.REFERENCED_TABLE_SCHEMA, ''),
	kcu.REFERENCED_TABLE_NAME,
	kcu.REFERENCED_COLUMN_NAME,
	COALESCE(rc.DELETE_RULE, ''),
	COALESCE(rc.UPDATE_RULE, '')
FROM information_schema.KEY_COLUMN_USAGE kcu
LEFT JOIN information_schema.REFERENTIAL_CONSTRAINTS rc
	ON rc.CONSTRAINT_SCHEMA = kcu.TABLE_SCHEMA
	AND rc.CONSTRAINT_NAME = kcu.CONSTRAINT_NAME
	AND rc.TABLE_NAME = kcu.TABLE_NAME
WHERE kcu.TABLE_SCHEMA = ?
	AND kcu.REFERENCED_TABLE_NAME IS NOT NULL
ORDER BY kcu.TABLE_NAME, kcu.CONSTRAINT_NAME, kcu.ORDINAL_POSITION`

	queryDBRoutines = `
SELECT
	ROUTINE_NAME,
	COALESCE(ROUTINE_TYPE, 'PROCEDURE'),
	COALESCE(ROUTINE_DEFINITION, ''),
	COALESCE(ROUTINE_COMMENT, '')
FROM information_schema.ROUTINES
WHERE ROUTINE_SCHEMA = ?
ORDER BY ROUTINE_NAME`

	queryDBTriggers = `
SELECT
	TRIGGER_NAME,
	EVENT_OBJECT_TABLE,
	COALESCE(ACTION_TIMING, ''),
	COALESCE(EVENT_MANIPULATION, ''),
	COALESCE(ACTION_STATEMENT, '')
FROM information_schema.TRIGGERS
WHERE TRIGGER_SCHEMA = ?
ORDER BY TRIGGER_NAME`

	queryMySQLUsers8 = `
SELECT
	User, Host,
	COALESCE(Super_priv, 'N'), COALESCE(Grant_priv, 'N'), COALESCE(account_locked, 'N'), 'N',
	COALESCE(Select_priv, 'N'), COALESCE(Insert_priv, 'N'), COALESCE(Update_priv, 'N'), COALESCE(Delete_priv, 'N'),
	COALESCE(Create_priv, 'N'), COALESCE(Drop_priv, 'N'), COALESCE(Alter_priv, 'N'), COALESCE(Execute_priv, 'N'),
	COALESCE(Process_priv, 'N'), COALESCE(Show_view_priv, 'N'), COALESCE(Trigger_priv, 'N'), COALESCE(Event_priv, 'N'),
	COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N'),
	COALESCE(File_priv, 'N'), COALESCE(Reload_priv, 'N'), COALESCE(Shutdown_priv, 'N'), COALESCE(References_priv, 'N'),
	COALESCE(Index_priv, 'N'), COALESCE(Create_tmp_table_priv, 'N'), COALESCE(Lock_tables_priv, 'N'),
	COALESCE(Repl_slave_priv, 'N'), COALESCE(Repl_client_priv, 'N'), COALESCE(Create_view_priv, 'N'),
	COALESCE(Create_user_priv, 'N'), COALESCE(Show_db_priv, 'N'),
	COALESCE(Create_tablespace_priv, 'N'), COALESCE(Create_role_priv, 'N'), COALESCE(Drop_role_priv, 'N'), 'N'
FROM mysql.user
ORDER BY User, Host`

	queryMySQLUsersMariaDB = `
SELECT
	User, Host,
	COALESCE(Super_priv, 'N'), COALESCE(Grant_priv, 'N'), 'N', COALESCE(is_role, 'N'),
	COALESCE(Select_priv, 'N'), COALESCE(Insert_priv, 'N'), COALESCE(Update_priv, 'N'), COALESCE(Delete_priv, 'N'),
	COALESCE(Create_priv, 'N'), COALESCE(Drop_priv, 'N'), COALESCE(Alter_priv, 'N'), COALESCE(Execute_priv, 'N'),
	COALESCE(Process_priv, 'N'), COALESCE(Show_view_priv, 'N'), COALESCE(Trigger_priv, 'N'), COALESCE(Event_priv, 'N'),
	COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N'),
	COALESCE(File_priv, 'N'), COALESCE(Reload_priv, 'N'), COALESCE(Shutdown_priv, 'N'), COALESCE(References_priv, 'N'),
	COALESCE(Index_priv, 'N'), COALESCE(Create_tmp_table_priv, 'N'), COALESCE(Lock_tables_priv, 'N'),
	COALESCE(Repl_slave_priv, 'N'), COALESCE(Repl_client_priv, 'N'), COALESCE(Create_view_priv, 'N'),
	COALESCE(Create_user_priv, 'N'), COALESCE(Show_db_priv, 'N'),
	COALESCE(Create_tablespace_priv, 'N'), 'N', 'N', COALESCE(Delete_history_priv, 'N')
FROM mysql.user
ORDER BY User, Host`

	queryMySQLUsersLegacy = `
SELECT
	User, Host,
	COALESCE(Super_priv, 'N'), COALESCE(Grant_priv, 'N'), 'N', 'N',
	COALESCE(Select_priv, 'N'), COALESCE(Insert_priv, 'N'), COALESCE(Update_priv, 'N'), COALESCE(Delete_priv, 'N'),
	COALESCE(Create_priv, 'N'), COALESCE(Drop_priv, 'N'), COALESCE(Alter_priv, 'N'), COALESCE(Execute_priv, 'N'),
	COALESCE(Process_priv, 'N'), COALESCE(Show_view_priv, 'N'), COALESCE(Trigger_priv, 'N'), COALESCE(Event_priv, 'N'),
	COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N'),
	COALESCE(File_priv, 'N'), COALESCE(Reload_priv, 'N'), COALESCE(Shutdown_priv, 'N'), COALESCE(References_priv, 'N'),
	COALESCE(Index_priv, 'N'), COALESCE(Create_tmp_table_priv, 'N'), COALESCE(Lock_tables_priv, 'N'),
	COALESCE(Repl_slave_priv, 'N'), COALESCE(Repl_client_priv, 'N'), COALESCE(Create_view_priv, 'N'),
	COALESCE(Create_user_priv, 'N'), COALESCE(Show_db_priv, 'N'),
	COALESCE(Create_tablespace_priv, 'N'), 'N', 'N', 'N'
FROM mysql.user
ORDER BY User, Host`

	queryMySQLUsersMinimal = `
SELECT
	User, Host,
	COALESCE(Super_priv, 'N'), COALESCE(Grant_priv, 'N'), 'N', 'N',
	COALESCE(Select_priv, 'N'), COALESCE(Insert_priv, 'N'), COALESCE(Update_priv, 'N'), COALESCE(Delete_priv, 'N'),
	COALESCE(Create_priv, 'N'), COALESCE(Drop_priv, 'N'), COALESCE(Alter_priv, 'N'), COALESCE(Execute_priv, 'N'),
	COALESCE(Process_priv, 'N'), COALESCE(Show_view_priv, 'N'), COALESCE(Trigger_priv, 'N'), COALESCE(Event_priv, 'N'),
	COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N'),
	COALESCE(File_priv, 'N'), COALESCE(Reload_priv, 'N'), COALESCE(Shutdown_priv, 'N'), COALESCE(References_priv, 'N'),
	COALESCE(Index_priv, 'N'), COALESCE(Create_tmp_table_priv, 'N'), COALESCE(Lock_tables_priv, 'N'),
	COALESCE(Repl_slave_priv, 'N'), COALESCE(Repl_client_priv, 'N'), COALESCE(Create_view_priv, 'N'),
	COALESCE(Create_user_priv, 'N'), COALESCE(Show_db_priv, 'N'),
	'N', 'N', 'N', 'N'
FROM mysql.user
ORDER BY User, Host`

	queryMySQLRoleEdges = `SELECT FROM_USER, FROM_HOST, TO_USER, TO_HOST FROM mysql.role_edges`

	queryMariaDBRolesMapping = `SELECT Role, '', User, Host FROM mysql.roles_mapping`

	queryMySQLGlobalGrants = `SELECT USER, HOST, PRIV, COALESCE(WITH_GRANT_OPTION, 'N') FROM mysql.global_grants`

	queryMariaDBGlobalPriv = `SELECT User, Host, COALESCE(JSON_VALUE(Priv, '$.access'), '0') FROM mysql.global_priv`

	queryMySQLProxiesPriv = `SELECT Host, User, Proxied_host, Proxied_user, With_grant FROM mysql.proxies_priv`

	queryMySQLPartialRevokes = `SELECT User, Host, COALESCE(CAST(JSON_EXTRACT(User_attributes, '$.Restrictions') AS CHAR), '') FROM mysql.user WHERE User_attributes IS NOT NULL AND JSON_EXTRACT(User_attributes, '$.Restrictions') IS NOT NULL`

	queryMySQLMandatoryRoles = `SELECT COALESCE(CAST(@@mandatory_roles AS CHAR), '')`

	queryMySQLDBGrants = `
SELECT
	Host, Db, User,
	COALESCE(Select_priv, 'N'), COALESCE(Insert_priv, 'N'), COALESCE(Update_priv, 'N'), COALESCE(Delete_priv, 'N'),
	COALESCE(Create_priv, 'N'), COALESCE(Drop_priv, 'N'), COALESCE(Alter_priv, 'N'), COALESCE(Execute_priv, 'N'),
	COALESCE(Grant_priv, 'N'), COALESCE(Trigger_priv, 'N'), COALESCE(Event_priv, 'N'), COALESCE(Create_view_priv, 'N'),
	COALESCE(Show_view_priv, 'N'), COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N'),
	COALESCE(References_priv, 'N'), COALESCE(Index_priv, 'N'), COALESCE(Create_tmp_table_priv, 'N'), COALESCE(Lock_tables_priv, 'N')
FROM mysql.db`

	queryMySQLTablesPriv = `
SELECT tp.Host, tp.User, tp.Table_name, COALESCE(CAST(tp.Table_priv AS CHAR), '')
FROM mysql.tables_priv tp
INNER JOIN mysql.user u ON u.User = tp.User AND u.Host = tp.Host
WHERE tp.Db = ?`

	queryMySQLProcsPriv = `
SELECT pp.Host, pp.User, pp.Routine_name, COALESCE(CAST(pp.Proc_priv AS CHAR), '')
FROM mysql.procs_priv pp
INNER JOIN mysql.user u ON u.User = pp.User AND u.Host = pp.Host
WHERE pp.Db = ?`

	queryMySQLColumnsPriv = `
SELECT cp.Host, cp.User, cp.Table_name, cp.Column_name, COALESCE(CAST(cp.Column_priv AS CHAR), '')
FROM mysql.columns_priv cp
INNER JOIN mysql.user u ON u.User = cp.User AND u.Host = cp.Host
WHERE cp.Db = ?`

	queryInfoSchemaUserPrivs = `SELECT GRANTEE, PRIVILEGE_TYPE FROM information_schema.USER_PRIVILEGES`

	queryInfoSchemaUserPrivsWithGrant = `SELECT GRANTEE, PRIVILEGE_TYPE, COALESCE(IS_GRANTABLE, 'NO') FROM information_schema.USER_PRIVILEGES`

	queryInfoSchemaSchemaPrivs = `SELECT GRANTEE, TABLE_SCHEMA, PRIVILEGE_TYPE FROM information_schema.SCHEMA_PRIVILEGES`

	queryInfoSchemaTablePrivs = `SELECT GRANTEE, TABLE_NAME, PRIVILEGE_TYPE FROM information_schema.TABLE_PRIVILEGES WHERE TABLE_SCHEMA = ?`

	queryInfoSchemaColumnPrivs = `SELECT GRANTEE, TABLE_NAME, COLUMN_NAME, PRIVILEGE_TYPE FROM information_schema.COLUMN_PRIVILEGES WHERE TABLE_SCHEMA = ?`

	queryPerfSchemaSetting = `SELECT CAST(@@performance_schema AS CHAR)`

	queryServerUptime = `SHOW GLOBAL STATUS LIKE 'Uptime'`

	queryServerTZOffsetSeconds = `SELECT TIMESTAMPDIFF(SECOND, UTC_TIMESTAMP(), NOW())`

	queryPerfSchemaProgramStats = `
SELECT
	OBJECT_SCHEMA,
	OBJECT_NAME,
	COUNT_STAR
FROM performance_schema.events_statements_summary_by_program
WHERE OBJECT_TYPE IN ('PROCEDURE', 'FUNCTION', 'TRIGGER')
	AND OBJECT_SCHEMA NOT IN ('mysql', 'information_schema', 'performance_schema', 'sys')
	AND COUNT_STAR > 0
ORDER BY COUNT_STAR DESC`

	queryEventSchedulerSetting = `SELECT CAST(@@event_scheduler AS CHAR)`

	queryScheduledEvents = `
SELECT
	EVENT_SCHEMA,
	EVENT_NAME,
	COALESCE(STATUS, ''),
	COALESCE(EVENT_TYPE, ''),
	COALESCE(CAST(INTERVAL_VALUE AS CHAR), ''),
	COALESCE(INTERVAL_FIELD, ''),
	COALESCE(CAST(LAST_EXECUTED AS CHAR), ''),
	COALESCE(EVENT_DEFINITION, '')
FROM information_schema.EVENTS
WHERE EVENT_SCHEMA NOT IN ('mysql', 'information_schema', 'performance_schema', 'sys')
ORDER BY EVENT_SCHEMA, EVENT_NAME`

	queryMySQLDBUsage = `
SELECT
	TABLE_SCHEMA,
	COALESCE(CAST(MIN(CREATE_TIME) AS CHAR), '') AS created_at,
	COALESCE(CAST(MAX(UPDATE_TIME) AS CHAR), '') AS last_write_at,
	COALESCE(CAST(MAX(CREATE_TIME) AS CHAR), '') AS ddl_modified_at
FROM information_schema.TABLES
WHERE TABLE_SCHEMA NOT IN ('mysql', 'information_schema', 'performance_schema', 'sys')
GROUP BY TABLE_SCHEMA
ORDER BY TABLE_SCHEMA`

	queryMySQLRoutineDDLByDB = `
SELECT
	ROUTINE_SCHEMA,
	COALESCE(CAST(MAX(LAST_ALTERED) AS CHAR), '') AS ddl_modified_at
FROM information_schema.ROUTINES
WHERE ROUTINE_SCHEMA NOT IN ('mysql', 'information_schema', 'performance_schema', 'sys')
GROUP BY ROUTINE_SCHEMA`

	queryMySQLPerfSchemaTableIO = `
SELECT
	OBJECT_SCHEMA,
	OBJECT_NAME,
	COALESCE(COUNT_READ, 0),
	COALESCE(COUNT_WRITE, 0)
FROM performance_schema.table_io_waits_summary_by_table
WHERE OBJECT_TYPE = 'TABLE'
	AND OBJECT_SCHEMA NOT IN ('mysql', 'information_schema', 'performance_schema', 'sys')
	AND (COUNT_READ > 0 OR COUNT_WRITE > 0)
ORDER BY (COUNT_READ + COUNT_WRITE) DESC
LIMIT 8001`

	queryMySQLDBTableTimestamps = `
SELECT
	TABLE_NAME,
	COALESCE(CAST(CREATE_TIME AS CHAR), ''),
	COALESCE(CAST(UPDATE_TIME AS CHAR), '')
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = ?
ORDER BY TABLE_NAME`

	queryInnodbFilePerTable = `SELECT COALESCE(@@innodb_file_per_table, 1)`

	queryDBObjectSizes = `
SELECT
	TABLE_NAME,
	COALESCE(DATA_LENGTH, 0) / 1048576.0 AS data_mb,
	COALESCE(INDEX_LENGTH, 0) / 1048576.0 AS index_mb,
	COALESCE(DATA_FREE, 0) / 1048576.0 AS data_free_mb,
	COALESCE(ENGINE, '') AS engine
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = ?
	AND TABLE_TYPE IN ('BASE TABLE', 'SYSTEM VERSIONED')`
)
