package mysql

const (
	queryServerVersion = `SELECT VERSION(), COALESCE(@@version_comment, ''), CURRENT_USER()`

	queryShowGrants = `SHOW GRANTS`

	queryDBExists = `SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = ?`

	queryDatabases = `
SELECT
	s.SCHEMA_NAME,
	COALESCE(s.DEFAULT_COLLATION_NAME, ''),
	COALESCE(s.DEFAULT_CHARACTER_SET_NAME, ''),
	COALESCE(ROUND(SUM(t.DATA_LENGTH + t.INDEX_LENGTH) / 1048576.0, 2), 0)
FROM information_schema.SCHEMATA s
LEFT JOIN information_schema.TABLES t
	ON t.TABLE_SCHEMA = s.SCHEMA_NAME
GROUP BY s.SCHEMA_NAME, s.DEFAULT_COLLATION_NAME, s.DEFAULT_CHARACTER_SET_NAME
ORDER BY s.SCHEMA_NAME`

	queryDatabasesLowImpact = `
SELECT
	SCHEMA_NAME,
	COALESCE(DEFAULT_COLLATION_NAME, ''),
	COALESCE(DEFAULT_CHARACTER_SET_NAME, ''),
	0
FROM information_schema.SCHEMATA
ORDER BY SCHEMA_NAME`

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
	COALESCE((SELECT CAST(MAX(LAST_ALTERED) AS CHAR) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = ?), '') AS max_rt_ts`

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
	COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N')
FROM mysql.user
ORDER BY User, Host`

	queryMySQLUsersMariaDB = `
SELECT
	User, Host,
	COALESCE(Super_priv, 'N'), COALESCE(Grant_priv, 'N'), 'N', COALESCE(is_role, 'N'),
	COALESCE(Select_priv, 'N'), COALESCE(Insert_priv, 'N'), COALESCE(Update_priv, 'N'), COALESCE(Delete_priv, 'N'),
	COALESCE(Create_priv, 'N'), COALESCE(Drop_priv, 'N'), COALESCE(Alter_priv, 'N'), COALESCE(Execute_priv, 'N'),
	COALESCE(Process_priv, 'N'), COALESCE(Show_view_priv, 'N'), COALESCE(Trigger_priv, 'N'), COALESCE(Event_priv, 'N'),
	COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N')
FROM mysql.user
ORDER BY User, Host`

	queryMySQLUsersLegacy = `
SELECT
	User, Host,
	COALESCE(Super_priv, 'N'), COALESCE(Grant_priv, 'N'), 'N', 'N',
	COALESCE(Select_priv, 'N'), COALESCE(Insert_priv, 'N'), COALESCE(Update_priv, 'N'), COALESCE(Delete_priv, 'N'),
	COALESCE(Create_priv, 'N'), COALESCE(Drop_priv, 'N'), COALESCE(Alter_priv, 'N'), COALESCE(Execute_priv, 'N'),
	COALESCE(Process_priv, 'N'), COALESCE(Show_view_priv, 'N'), COALESCE(Trigger_priv, 'N'), COALESCE(Event_priv, 'N'),
	COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N')
FROM mysql.user
ORDER BY User, Host`

	queryMySQLRoleEdges = `SELECT FROM_USER, FROM_HOST, TO_USER, TO_HOST FROM mysql.role_edges`

	queryMariaDBRolesMapping = `SELECT Role, '', User, Host FROM mysql.roles_mapping`

	queryMySQLDBGrants = `
SELECT
	Host, Db, User,
	COALESCE(Select_priv, 'N'), COALESCE(Insert_priv, 'N'), COALESCE(Update_priv, 'N'), COALESCE(Delete_priv, 'N'),
	COALESCE(Create_priv, 'N'), COALESCE(Drop_priv, 'N'), COALESCE(Alter_priv, 'N'), COALESCE(Execute_priv, 'N'),
	COALESCE(Grant_priv, 'N'), COALESCE(Trigger_priv, 'N'), COALESCE(Event_priv, 'N'), COALESCE(Create_view_priv, 'N'),
	COALESCE(Show_view_priv, 'N'), COALESCE(Create_routine_priv, 'N'), COALESCE(Alter_routine_priv, 'N')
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

	queryInfoSchemaUserPrivs = `SELECT GRANTEE, PRIVILEGE_TYPE FROM information_schema.USER_PRIVILEGES`

	queryInfoSchemaSchemaPrivs = `SELECT GRANTEE, TABLE_SCHEMA, PRIVILEGE_TYPE FROM information_schema.SCHEMA_PRIVILEGES`

	queryInfoSchemaTablePrivs = `SELECT GRANTEE, TABLE_NAME, PRIVILEGE_TYPE FROM information_schema.TABLE_PRIVILEGES WHERE TABLE_SCHEMA = ?`

	queryPerfSchemaSetting = `SELECT CAST(@@performance_schema AS CHAR)`

	queryServerUptime = `SHOW GLOBAL STATUS LIKE 'Uptime'`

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
LIMIT 8000`

	queryMySQLDBTableTimestamps = `
SELECT
	TABLE_NAME,
	COALESCE(CAST(CREATE_TIME AS CHAR), ''),
	COALESCE(CAST(UPDATE_TIME AS CHAR), '')
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = ?
ORDER BY TABLE_NAME`
)
