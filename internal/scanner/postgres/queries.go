package postgres

const (
	queryServerVersion = `SELECT
	current_setting('server_version') AS server_version,
	CAST(current_setting('server_version_num') AS integer) AS server_version_num,
	version() AS full_version,
	current_user AS current_user_name`

	queryServerAuditLegacy = `SELECT
	r.rolsuper,
	r.rolcreaterole,
	r.rolcreatedb,
	r.rolbypassrls,
	r.rolreplication
FROM pg_catalog.pg_roles r
WHERE r.rolname = current_user`

	queryServerAudit = `SELECT
	r.rolsuper,
	r.rolcreaterole,
	r.rolcreatedb,
	r.rolbypassrls,
	r.rolreplication,
	pg_catalog.pg_has_role(current_user, 'pg_monitor', 'USAGE') AS has_pg_monitor
FROM pg_catalog.pg_roles r
WHERE r.rolname = current_user`

	// Predefined roles that act beyond reading catalog metadata. CASE keeps pg_has_role
	// from being evaluated for role names an older server does not have.
	queryServerPrivilegedRoles = `SELECT
	COALESCE(pg_catalog.string_agg(v.rolname, ',' ORDER BY v.rolname), '') AS privileged_roles
FROM (VALUES
	('pg_signal_backend'), ('pg_read_server_files'), ('pg_write_server_files'),
	('pg_execute_server_program'), ('pg_write_all_data'), ('pg_checkpoint'),
	('pg_maintain'), ('pg_create_subscription')
) AS v(rolname)
WHERE CASE
	WHEN pg_catalog.to_regrole(v.rolname) IS NULL THEN false
	ELSE pg_catalog.pg_has_role(current_user, v.rolname, 'USAGE')
END`

	queryDatabaseAudit = `SELECT
	pg_catalog.has_database_privilege(current_user, current_database(), 'CREATE') AS can_create_db,
	pg_catalog.has_database_privilege(current_user, current_database(), 'CONNECT') AS can_connect_db`

	querySchemaPrivileges = `SELECT
	n.nspname AS schema_name,
	pg_catalog.has_schema_privilege(current_user, n.oid, 'CREATE') AS user_has_create,
	EXISTS (
		SELECT 1
		FROM pg_catalog.aclexplode(COALESCE(n.nspacl, pg_catalog.acldefault('n', n.nspowner))) a
		WHERE a.grantee = 0
		  AND a.privilege_type = 'CREATE'
	) AS public_has_create,
	(
		pg_catalog.pg_has_role(current_user, n.nspowner, 'USAGE')
		OR EXISTS (
			SELECT 1
			FROM pg_catalog.aclexplode(COALESCE(n.nspacl, pg_catalog.acldefault('n', n.nspowner))) a
			WHERE a.grantee <> 0
			  AND pg_catalog.pg_has_role(current_user, a.grantee, 'USAGE')
			  AND a.privilege_type = 'CREATE'
		)
	) AS direct_or_role_create
FROM pg_catalog.pg_namespace n
WHERE n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname`

	queryTableWritePrivilegesLegacy = `SELECT
	COALESCE(bool_or(pg_catalog.has_table_privilege(current_user, c.oid, 'INSERT')), false) AS can_insert,
	COALESCE(bool_or(pg_catalog.has_table_privilege(current_user, c.oid, 'UPDATE')), false) AS can_update,
	COALESCE(bool_or(pg_catalog.has_table_privilege(current_user, c.oid, 'DELETE')), false) AS can_delete,
	COALESCE(bool_or(pg_catalog.has_table_privilege(current_user, c.oid, 'TRUNCATE')), false) AS can_truncate
FROM pg_catalog.pg_class c
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'v', 'm', 'f')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'`

	queryTableWritePrivileges = `SELECT
	COALESCE(bool_or(pg_catalog.has_table_privilege(current_user, c.oid, 'INSERT')), false) AS can_insert,
	COALESCE(bool_or(pg_catalog.has_table_privilege(current_user, c.oid, 'UPDATE')), false) AS can_update,
	COALESCE(bool_or(pg_catalog.has_table_privilege(current_user, c.oid, 'DELETE')), false) AS can_delete,
	COALESCE(bool_or(pg_catalog.has_table_privilege(current_user, c.oid, 'TRUNCATE')), false) AS can_truncate
FROM pg_catalog.pg_class c
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'`

	queryDatabases = `SELECT
	d.datname,
	COALESCE(pg_catalog.pg_get_userbyid(d.datdba), '') AS owner,
	COALESCE(d.datcollate, '') AS collation,
	CASE
		WHEN pg_catalog.has_database_privilege(current_user, d.oid, 'CONNECT')
			THEN CAST(pg_catalog.pg_database_size(d.oid) AS double precision) / 1048576.0
		ELSE 0.0
	END AS size_mb,
	d.datistemplate,
	d.datallowconn,
	pg_catalog.has_database_privilege(current_user, d.oid, 'CONNECT') AS has_connect,
	COALESCE(pg_catalog.pg_encoding_to_char(d.encoding), '') AS encoding
FROM pg_catalog.pg_database d
WHERE NOT d.datistemplate
  AND d.datallowconn
  AND pg_catalog.has_database_privilege(current_user, d.oid, 'CONNECT')
ORDER BY d.datname`

	queryDatabasesLowImpact = `SELECT
	d.datname,
	COALESCE(pg_catalog.pg_get_userbyid(d.datdba), '') AS owner,
	COALESCE(d.datcollate, '') AS collation,
	CAST(0.0 AS double precision) AS size_mb,
	d.datistemplate,
	d.datallowconn,
	pg_catalog.has_database_privilege(current_user, d.oid, 'CONNECT') AS has_connect,
	COALESCE(pg_catalog.pg_encoding_to_char(d.encoding), '') AS encoding
FROM pg_catalog.pg_database d
WHERE NOT d.datistemplate
  AND d.datallowconn
  AND pg_catalog.has_database_privilege(current_user, d.oid, 'CONNECT')
ORDER BY d.datname`

	queryPGDatabaseSizes = `SELECT
	d.datname,
	COALESCE(CAST(pg_catalog.pg_database_size(d.oid) AS double precision) / 1048576.0, 0.0) AS size_mb
FROM pg_catalog.pg_database d
WHERE NOT d.datistemplate
  AND d.datallowconn
  AND pg_catalog.has_database_privilege(current_user, d.oid, 'CONNECT')
ORDER BY d.datname`

	queryRoles = `SELECT
	r.oid,
	r.rolname,
	CASE WHEN r.rolcanlogin THEN 'LOGIN_ROLE' ELSE 'GROUP_ROLE' END AS principal_type,
	r.rolsuper,
	COALESCE(r.rolvaliduntil < CURRENT_TIMESTAMP, false) AS is_disabled,
	r.rolcreatedb,
	r.rolcreaterole,
	r.rolbypassrls,
	r.rolreplication,
	r.rolinherit
FROM pg_catalog.pg_roles r
ORDER BY r.oid`

	queryRoleMemberships = `SELECT
	m.member,
	m.roleid,
	bool_or(m.inherit_option) AS inherit_option,
	bool_or(m.set_option) AS set_option,
	bool_or(m.admin_option) AS admin_option
FROM pg_catalog.pg_auth_members m
GROUP BY m.member, m.roleid`

	queryRoleMembershipsLegacy = `SELECT
	m.member,
	m.roleid,
	bool_or(m.admin_option) AS admin_option
FROM pg_catalog.pg_auth_members m
GROUP BY m.member, m.roleid`

	queryDatabaseACL = `SELECT DISTINCT
	d.datname,
	a.grantee,
	a.privilege_type,
	a.is_grantable
FROM pg_catalog.pg_database d
CROSS JOIN LATERAL pg_catalog.aclexplode(COALESCE(d.datacl, pg_catalog.acldefault('d', d.datdba))) a
WHERE NOT d.datistemplate
  AND d.datallowconn
ORDER BY d.datname, a.grantee, a.privilege_type`

	querySessions = `SELECT
	COALESCE(a.datname, '') AS database_name,
	COALESCE(a.usename, '') AS login_name,
	COALESCE(a.client_hostname, '') AS client_host,
	COALESCE(host(a.client_addr), '') AS client_ip,
	COALESCE(a.application_name, '') AS app_name,
	COUNT(*) AS session_count
FROM pg_catalog.pg_stat_activity a
WHERE a.pid <> pg_backend_pid()
GROUP BY
	COALESCE(a.datname, ''),
	COALESCE(a.usename, ''),
	COALESCE(a.client_hostname, ''),
	COALESCE(host(a.client_addr), ''),
	COALESCE(a.application_name, '')`

	queryDBObjectsLegacy = `SELECT
	n.nspname AS schema_name,
	c.relname AS name,
	c.relkind::text AS relkind,
	COALESCE(parent_ns.nspname, '') AS parent_schema,
	COALESCE(parent_cls.relname, '') AS parent_name,
	GREATEST(CAST(c.reltuples AS bigint), 0) AS row_estimate,
	COALESCE(pg_catalog.obj_description(c.oid, 'pg_class'), '') AS description,
	CASE
		WHEN c.relkind IN ('v', 'm') THEN COALESCE(pg_catalog.pg_get_viewdef(c.oid, true), '')
		ELSE ''
	END AS view_def
FROM pg_catalog.pg_class c
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN pg_catalog.pg_inherits inh ON inh.inhrelid = c.oid AND inh.inhseqno = 1
LEFT JOIN pg_catalog.pg_class parent_cls ON parent_cls.oid = inh.inhparent
LEFT JOIN pg_catalog.pg_namespace parent_ns ON parent_ns.oid = parent_cls.relnamespace
WHERE c.relkind IN ('r', 'v', 'm', 'f')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, c.relname`

	queryDBObjects = `SELECT
	n.nspname AS schema_name,
	c.relname AS name,
	c.relkind::text AS relkind,
	COALESCE(parent_ns.nspname, '') AS parent_schema,
	COALESCE(parent_cls.relname, '') AS parent_name,
	GREATEST(CAST(c.reltuples AS bigint), 0) AS row_estimate,
	COALESCE(pg_catalog.obj_description(c.oid, 'pg_class'), '') AS description,
	CASE
		WHEN c.relkind IN ('v', 'm') THEN COALESCE(pg_catalog.pg_get_viewdef(c.oid, true), '')
		ELSE ''
	END AS view_def
FROM pg_catalog.pg_class c
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN pg_catalog.pg_inherits inh ON inh.inhrelid = c.oid AND inh.inhseqno = 1
LEFT JOIN pg_catalog.pg_class parent_cls ON parent_cls.oid = inh.inhparent
LEFT JOIN pg_catalog.pg_namespace parent_ns ON parent_ns.oid = parent_cls.relnamespace
WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, c.relname`

	queryDBColumnsLegacy = `SELECT
	n.nspname AS schema_name,
	c.relname AS table_name,
	a.attnum AS ordinal_pos,
	a.attname AS column_name,
	pg_catalog.format_type(a.atttypid, a.atttypmod) AS data_type,
	NOT a.attnotnull AS is_nullable,
	(pk.attnum IS NOT NULL) AS is_pk,
	COALESCE(pg_catalog.pg_get_expr(ad.adbin, ad.adrelid), '') AS default_expr,
	COALESCE(pg_catalog.col_description(c.oid, a.attnum), '') AS description,
	a.atttypid AS type_oid
FROM pg_catalog.pg_attribute a
INNER JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN (
	SELECT DISTINCT i.indrelid, pk_att.attnum
	FROM pg_catalog.pg_index i
	CROSS JOIN LATERAL unnest(i.indkey) AS pk_att(attnum)
	WHERE i.indisprimary
) pk ON pk.indrelid = c.oid AND pk.attnum = a.attnum
LEFT JOIN pg_catalog.pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
WHERE a.attnum > 0
  AND NOT a.attisdropped
  AND c.relkind IN ('r', 'v', 'm', 'f')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, c.relname, a.attnum`

	queryDBColumns = `SELECT
	n.nspname AS schema_name,
	c.relname AS table_name,
	a.attnum AS ordinal_pos,
	a.attname AS column_name,
	pg_catalog.format_type(a.atttypid, a.atttypmod) AS data_type,
	NOT a.attnotnull AS is_nullable,
	(pk.attnum IS NOT NULL) AS is_pk,
	COALESCE(pg_catalog.pg_get_expr(ad.adbin, ad.adrelid), '') AS default_expr,
	COALESCE(pg_catalog.col_description(c.oid, a.attnum), '') AS description,
	a.atttypid AS type_oid
FROM pg_catalog.pg_attribute a
INNER JOIN pg_catalog.pg_class c ON c.oid = a.attrelid
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN (
	SELECT DISTINCT i.indrelid, pk_att.attnum
	FROM pg_catalog.pg_index i
	CROSS JOIN LATERAL unnest(i.indkey) AS pk_att(attnum)
	WHERE i.indisprimary
) pk ON pk.indrelid = c.oid AND pk.attnum = a.attnum
LEFT JOIN pg_catalog.pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
WHERE a.attnum > 0
  AND NOT a.attisdropped
  AND c.relkind IN ('r', 'p', 'v', 'm', 'f')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, c.relname, a.attnum`

	queryDBCheckConstraints = `SELECT
	n.nspname AS schema_name,
	c.relname AS table_name,
	COALESCE(a.attname, '') AS column_name,
	con.conname AS constraint_name,
	COALESCE(pg_catalog.pg_get_constraintdef(con.oid, true), '') AS definition
FROM pg_catalog.pg_constraint con
INNER JOIN pg_catalog.pg_class c ON c.oid = con.conrelid
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
LEFT JOIN pg_catalog.pg_attribute a ON a.attrelid = con.conrelid
	AND a.attnum = ANY(con.conkey)
WHERE con.contype = 'c'
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, c.relname, con.conname`

	queryDBEnumValues = `SELECT
	e.enumtypid AS type_oid,
	t.typname AS type_name,
	e.enumlabel AS enum_label
FROM pg_catalog.pg_enum e
INNER JOIN pg_catalog.pg_type t ON t.oid = e.enumtypid
ORDER BY e.enumtypid, e.enumsortorder`

	queryDBForeignKeys = `SELECT
	con.conname AS constraint_name,
	sn.nspname AS src_schema,
	sc.relname AS src_table,
	sa.attname AS src_column,
	dn.nspname AS dst_schema,
	dc.relname AS dst_table,
	da.attname AS dst_column
FROM pg_catalog.pg_constraint con
INNER JOIN pg_catalog.pg_class sc ON sc.oid = con.conrelid
INNER JOIN pg_catalog.pg_namespace sn ON sn.oid = sc.relnamespace
INNER JOIN pg_catalog.pg_class dc ON dc.oid = con.confrelid
INNER JOIN pg_catalog.pg_namespace dn ON dn.oid = dc.relnamespace
CROSS JOIN LATERAL unnest(con.conkey, con.confkey) WITH ORDINALITY AS k(src_attnum, dst_attnum, ord)
INNER JOIN pg_catalog.pg_attribute sa ON sa.attrelid = con.conrelid AND sa.attnum = k.src_attnum
INNER JOIN pg_catalog.pg_attribute da ON da.attrelid = con.confrelid AND da.attnum = k.dst_attnum
WHERE con.contype = 'f'
  AND sn.nspname <> 'pg_catalog'
  AND sn.nspname <> 'information_schema'
  AND sn.nspname NOT LIKE 'pg_toast%'
  AND sn.nspname NOT LIKE 'pg_temp_%'
  AND dn.nspname <> 'pg_catalog'
  AND dn.nspname <> 'information_schema'
  AND dn.nspname NOT LIKE 'pg_toast%'
  AND dn.nspname NOT LIKE 'pg_temp_%'
ORDER BY con.conname, k.ord`

	queryDBRoutinesLegacy = `SELECT
	n.nspname AS schema_name,
	p.proname AS name,
	CASE
		WHEN pg_catalog.format_type(p.prorettype, NULL) = 'trigger' THEN 'trigger'
		ELSE 'function'
	END AS routine_type,
	pg_catalog.pg_get_function_arguments(p.oid) AS signature,
	COALESCE(pg_catalog.obj_description(p.oid, 'pg_proc'), '') AS description,
	CASE
		WHEN l.lanname IN ('c', 'internal') THEN COALESCE(p.prosrc, '')
		ELSE COALESCE(pg_catalog.pg_get_functiondef(p.oid), COALESCE(p.prosrc, ''))
	END AS definition
FROM pg_catalog.pg_proc p
INNER JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
INNER JOIN pg_catalog.pg_language l ON l.oid = p.prolang
WHERE NOT p.proisagg
  AND NOT p.proiswindow
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, p.proname`

	queryDBRoutines = `SELECT
	n.nspname AS schema_name,
	p.proname AS name,
	CASE
		WHEN p.prokind = 'p' THEN 'procedure'
		WHEN pg_catalog.format_type(p.prorettype, NULL) = 'trigger' THEN 'trigger'
		ELSE 'function'
	END AS routine_type,
	pg_catalog.pg_get_function_arguments(p.oid) AS signature,
	COALESCE(pg_catalog.obj_description(p.oid, 'pg_proc'), '') AS description,
	CASE
		WHEN l.lanname IN ('c', 'internal') THEN COALESCE(p.prosrc, '')
		ELSE COALESCE(pg_catalog.pg_get_functiondef(p.oid), COALESCE(p.prosrc, ''))
	END AS definition
FROM pg_catalog.pg_proc p
INNER JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
INNER JOIN pg_catalog.pg_language l ON l.oid = p.prolang
WHERE p.prokind IN ('f', 'p')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, p.proname`

	queryDBTriggers = `SELECT
	n.nspname AS schema_name,
	c.relname AS table_name,
	t.tgname AS trigger_name,
	COALESCE(pg_catalog.obj_description(t.oid, 'pg_trigger'), '') AS description,
	COALESCE(pg_catalog.pg_get_triggerdef(t.oid, true), '') AS definition
FROM pg_catalog.pg_trigger t
INNER JOIN pg_catalog.pg_class c ON c.oid = t.tgrelid
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE NOT t.tgisinternal
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, c.relname, t.tgname`

	queryDBForeignServers = `SELECT
	fs.oid,
	fs.srvname,
	COALESCE(fdw.fdwname, '') AS fdw_name,
	COALESCE(fs.srvtype, '') AS srv_type,
	COALESCE(fs.srvversion, '') AS srv_version,
	COALESCE(fs.srvoptions, ARRAY[]::text[]) AS srv_options
FROM pg_catalog.pg_foreign_server fs
LEFT JOIN pg_catalog.pg_foreign_data_wrapper fdw ON fdw.oid = fs.srvfdw
ORDER BY fs.srvname`

	queryDBUserMappings = `SELECT
	um.srvid,
	COALESCE(um.usename, '') AS user_name,
	COALESCE(um.umoptions, ARRAY[]::text[]) AS um_options
FROM pg_catalog.pg_user_mappings um
ORDER BY um.srvid, um.usename`

	queryDBTablePermissions = `SELECT DISTINCT
	n.nspname AS schema_name,
	c.relname AS object_name,
	c.relkind::text AS relkind,
	a.grantee,
	a.privilege_type,
	a.is_grantable
FROM pg_catalog.pg_class c
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
CROSS JOIN LATERAL pg_catalog.aclexplode(
	COALESCE(
		c.relacl,
		pg_catalog.acldefault(CASE WHEN c.relkind = 'S' THEN 's'::"char" ELSE 'r'::"char" END, c.relowner)
	)
) a
WHERE c.relkind NOT IN ('i', 'I', 't', 'c')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, c.relname, a.grantee, a.privilege_type`

	queryDBSchemaPermissions = `SELECT DISTINCT
	n.nspname AS schema_name,
	a.grantee,
	a.privilege_type,
	a.is_grantable
FROM pg_catalog.pg_namespace n
CROSS JOIN LATERAL pg_catalog.aclexplode(COALESCE(n.nspacl, pg_catalog.acldefault('n', n.nspowner))) a
WHERE n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, a.grantee, a.privilege_type`

	queryDBColumnPermissions = `SELECT DISTINCT
	n.nspname AS schema_name,
	c.relname AS table_name,
	att.attname AS column_name,
	a.grantee,
	a.privilege_type,
	a.is_grantable
FROM pg_catalog.pg_attribute att
INNER JOIN pg_catalog.pg_class c ON c.oid = att.attrelid
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
CROSS JOIN LATERAL pg_catalog.aclexplode(att.attacl) a
WHERE att.attnum > 0
  AND NOT att.attisdropped
  AND att.attacl IS NOT NULL
  AND c.relkind NOT IN ('S', 'i', 't', 'c')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, c.relname, att.attname, a.grantee, a.privilege_type`

	// A NULL proacl means the built-in default (owner + PUBLIC may EXECUTE), so it is expanded too.
	queryDBRoutinePermissions = `SELECT DISTINCT
	n.nspname AS schema_name,
	p.proname AS routine_name,
	a.grantee,
	a.privilege_type,
	a.is_grantable
FROM pg_catalog.pg_proc p
INNER JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
CROSS JOIN LATERAL pg_catalog.aclexplode(COALESCE(p.proacl, pg_catalog.acldefault('f', p.proowner))) a
WHERE n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'
ORDER BY n.nspname, p.proname, a.grantee, a.privilege_type`

	queryDBSchemaFingerprint = `SELECT
	cls.obj_count,
	cls.max_obj_oid,
	cls.total_attrs,
	cls.max_obj_xmin,
	prc.proc_count,
	prc.max_proc_xmin,
	con.con_count,
	con.max_con_oid,
	con.max_con_xmin,
	rw.rw_count,
	rw.max_rw_xmin,
	trg.trg_count,
	trg.max_trg_oid,
	trg.max_trg_xmin,
	enm.enm_count,
	enm.max_enm_oid
FROM (
	SELECT
		COUNT(*) AS obj_count,
		COALESCE(MAX(c.oid)::bigint, 0) AS max_obj_oid,
		COALESCE(SUM(c.relnatts), 0) AS total_attrs,
		COALESCE(MAX(CAST(c.xmin::text AS bigint)), 0) AS max_obj_xmin
	FROM pg_catalog.pg_class c
	INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
	WHERE c.relkind IN ('r', 'p', 'v', 'm', 'f')
	  AND n.nspname <> 'pg_catalog'
	  AND n.nspname <> 'information_schema'
	  AND n.nspname NOT LIKE 'pg_toast%'
	  AND n.nspname NOT LIKE 'pg_temp_%'
) cls
CROSS JOIN (
	SELECT
		COUNT(*) AS proc_count,
		COALESCE(MAX(CAST(p.xmin::text AS bigint)), 0) AS max_proc_xmin
	FROM pg_catalog.pg_proc p
	INNER JOIN pg_catalog.pg_namespace n ON n.oid = p.pronamespace
	WHERE n.nspname <> 'pg_catalog'
	  AND n.nspname <> 'information_schema'
	  AND n.nspname NOT LIKE 'pg_toast%'
	  AND n.nspname NOT LIKE 'pg_temp_%'
) prc
CROSS JOIN (
	SELECT
		COUNT(*) AS con_count,
		COALESCE(MAX(k.oid)::bigint, 0) AS max_con_oid,
		COALESCE(MAX(CAST(k.xmin::text AS bigint)), 0) AS max_con_xmin
	FROM pg_catalog.pg_constraint k
	INNER JOIN pg_catalog.pg_namespace n ON n.oid = k.connamespace
	WHERE n.nspname <> 'pg_catalog'
	  AND n.nspname <> 'information_schema'
	  AND n.nspname NOT LIKE 'pg_toast%'
	  AND n.nspname NOT LIKE 'pg_temp_%'
) con
CROSS JOIN (
	SELECT
		COUNT(*) AS rw_count,
		COALESCE(MAX(CAST(r.xmin::text AS bigint)), 0) AS max_rw_xmin
	FROM pg_catalog.pg_rewrite r
	INNER JOIN pg_catalog.pg_class c ON c.oid = r.ev_class
	INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
	WHERE c.relkind IN ('v', 'm')
	  AND n.nspname <> 'pg_catalog'
	  AND n.nspname <> 'information_schema'
	  AND n.nspname NOT LIKE 'pg_toast%'
	  AND n.nspname NOT LIKE 'pg_temp_%'
) rw
CROSS JOIN (
	SELECT
		COUNT(*) AS trg_count,
		COALESCE(MAX(t.oid)::bigint, 0) AS max_trg_oid,
		COALESCE(MAX(CAST(t.xmin::text AS bigint)), 0) AS max_trg_xmin
	FROM pg_catalog.pg_trigger t
	INNER JOIN pg_catalog.pg_class c ON c.oid = t.tgrelid
	INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
	WHERE NOT t.tgisinternal
	  AND n.nspname <> 'pg_catalog'
	  AND n.nspname <> 'information_schema'
	  AND n.nspname NOT LIKE 'pg_toast%'
	  AND n.nspname NOT LIKE 'pg_temp_%'
) trg
CROSS JOIN (
	SELECT
		COUNT(*) AS enm_count,
		COALESCE(MAX(e.oid)::bigint, 0) AS max_enm_oid
	FROM pg_catalog.pg_enum e
	INNER JOIN pg_catalog.pg_type ty ON ty.oid = e.enumtypid
	INNER JOIN pg_catalog.pg_namespace n ON n.oid = ty.typnamespace
	WHERE ty.typtype = 'e'
	  AND n.nspname <> 'pg_catalog'
	  AND n.nspname <> 'information_schema'
	  AND n.nspname NOT LIKE 'pg_toast%'
	  AND n.nspname NOT LIKE 'pg_temp_%'
) enm`
)

// Activity: optional server features (track_functions, pg_cron). All of it is catalog reads.
const (
	// cron.database_name only exists once pg_cron is in shared_preload_libraries, and pg_cron marks it
	// superuser-only: current_setting() raises for a plain role, while pg_settings just hides the row.
	// The last two columns tell "not loaded" from "this role may not look".
	queryActivitySettings = `SELECT
	current_setting('track_functions') AS track_functions,
	COALESCE((SELECT s.setting FROM pg_catalog.pg_settings s WHERE s.name = 'cron.database_name'), '') AS cron_database,
	COALESCE((SELECT r.rolsuper FROM pg_catalog.pg_roles r WHERE r.rolname = current_user), false)
		OR EXISTS (
			SELECT 1 FROM pg_catalog.pg_roles m
			WHERE m.rolname = 'pg_read_all_settings' AND pg_catalog.pg_has_role(current_user, m.oid, 'USAGE')
		) AS reads_all_settings,
	EXISTS (SELECT 1 FROM pg_catalog.pg_available_extensions e WHERE e.name = 'pg_cron') AS cron_packaged`

	// One row per function name (overloads added up). With track_functions = all the view also counts
	// SQL-language system functions, including the ones this scan calls, so system schemas are left out.
	// PostgreSQL keeps no last-run time; the window
	// is the age of this database's counters, 0 when the server does not say.
	queryDBFunctionStats = `SELECT
	f.schemaname::text AS schema_name,
	f.funcname::text AS routine_name,
	SUM(f.calls)::bigint AS run_count,
	COALESCE((
		SELECT EXTRACT(EPOCH FROM (now() - d.stats_reset))::bigint
		FROM pg_catalog.pg_stat_database d
		WHERE d.datname = current_database()
	), 0) AS window_seconds
FROM pg_catalog.pg_stat_user_functions f
WHERE f.schemaname NOT IN ('pg_catalog', 'information_schema')
GROUP BY f.schemaname, f.funcname
HAVING SUM(f.calls) > 0
ORDER BY 1, 2`

	// Looks the tables up by OID so a missing schema or missing USAGE answers false, not an error.
	queryCronProbe = `SELECT
	EXISTS (
		SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'cron' AND c.relname = 'job'
	) AS installed,
	COALESCE(has_schema_privilege((SELECT n.oid FROM pg_catalog.pg_namespace n WHERE n.nspname = 'cron'), 'USAGE'), false) AS schema_usage,
	COALESCE(has_table_privilege((
		SELECT c.oid FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'cron' AND c.relname = 'job'), 'SELECT'), false) AS job_select,
	COALESCE(has_table_privilege((
		SELECT c.oid FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'cron' AND c.relname = 'job_run_details'), 'SELECT'), false) AS runs_select,
	(
		COALESCE((SELECT r.rolsuper OR r.rolbypassrls FROM pg_catalog.pg_roles r WHERE r.rolname = current_user), false)
		OR NOT COALESCE((
			SELECT c.relrowsecurity FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'cron' AND c.relname = 'job'), false)
		OR EXISTS (
			SELECT 1 FROM pg_catalog.pg_policies p
			WHERE p.schemaname = 'cron' AND p.tablename = 'job' AND p.cmd IN ('SELECT', 'ALL') AND p.qual = 'true'
				AND (current_user = ANY (p.roles) OR 'public' = ANY (p.roles)))
	) AS sees_all_rows`

	// jobname (pg_cron 1.3) and active (1.1) are read through to_jsonb so older versions still answer.
	queryCronJobs = `SELECT
	j.jobid,
	COALESCE(to_jsonb(j)->>'jobname', '') AS job_name,
	COALESCE((to_jsonb(j)->>'active')::boolean, true) AS active,
	j.schedule,
	j.command,
	j.database
FROM cron.job j
ORDER BY j.jobid`

	queryCronRunHistory = `SELECT
	d.jobid,
	COUNT(*)::bigint AS run_count,
	COUNT(*) FILTER (WHERE d.status = 'failed')::bigint AS fail_count,
	COALESCE(EXTRACT(EPOCH FROM (now() - MIN(d.start_time)))::bigint, 0) AS window_seconds,
	COALESCE(to_char(MAX(d.start_time) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS last_run_at,
	COALESCE((array_agg(d.status ORDER BY d.runid DESC))[1], '') AS last_status,
	COALESCE(to_char(MAX(d.start_time) FILTER (WHERE d.status = 'failed') AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS last_failed_at,
	COALESCE(LEFT((array_agg(d.return_message ORDER BY d.runid DESC) FILTER (WHERE d.status = 'failed'))[1], 500), '') AS last_error
FROM cron.job_run_details d
WHERE d.jobid IS NOT NULL
GROUP BY d.jobid`

	queryPGUsageServer = `SELECT
	d.datname,
	COALESCE(to_char(pg_postmaster_start_time() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS server_started_at,
	COALESCE(to_char(d.stats_reset AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS stats_since,
	0::bigint AS read_ops,
	0::bigint AS write_ops,
	CAST(current_setting('server_version_num') AS integer) AS server_version_num
FROM pg_catalog.pg_stat_database d
INNER JOIN pg_catalog.pg_database db ON db.oid = d.datid
WHERE NOT db.datistemplate AND db.datallowconn
ORDER BY d.datname`

	queryPGTableUsage16 = `SELECT
	COALESCE(t.schemaname::text, '') AS schema_name,
	COALESCE(t.relname::text, '') AS object_name,
	COALESCE(to_char(GREATEST(t.last_seq_scan, t.last_idx_scan) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), '') AS last_read_at,
	COALESCE(t.seq_scan + COALESCE(t.idx_scan, 0), 0)::bigint AS read_ops,
	COALESCE(t.n_tup_ins + t.n_tup_upd + t.n_tup_del, 0)::bigint AS write_ops
FROM pg_catalog.pg_stat_user_tables t
ORDER BY t.schemaname, t.relname`

	queryPGTableUsageLegacy = `SELECT
	COALESCE(t.schemaname::text, '') AS schema_name,
	COALESCE(t.relname::text, '') AS object_name,
	'' AS last_read_at,
	COALESCE(t.seq_scan + COALESCE(t.idx_scan, 0), 0)::bigint AS read_ops,
	COALESCE(t.n_tup_ins + t.n_tup_upd + t.n_tup_del, 0)::bigint AS write_ops
FROM pg_catalog.pg_stat_user_tables t
ORDER BY t.schemaname, t.relname`

	queryDBObjectSizes = `SELECT
	n.nspname::text AS schema_name,
	c.relname::text AS table_name,
	GREATEST(COALESCE(pg_catalog.pg_table_size(c.oid), 0) - COALESCE(pg_catalog.pg_total_relation_size(NULLIF(c.reltoastrelid, 0)), 0), 0)::double precision / 1048576.0 AS data_mb,
	COALESCE(pg_catalog.pg_indexes_size(c.oid), 0)::double precision / 1048576.0 AS index_mb,
	COALESCE(pg_catalog.pg_total_relation_size(NULLIF(c.reltoastrelid, 0)), 0)::double precision / 1048576.0 AS lob_mb,
	COALESCE(pg_catalog.pg_total_relation_size(c.oid), 0)::double precision / 1048576.0 AS total_mb
FROM pg_catalog.pg_class c
INNER JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r', 'm')
  AND n.nspname <> 'pg_catalog'
  AND n.nspname <> 'information_schema'
  AND n.nspname NOT LIKE 'pg_toast%'
  AND n.nspname NOT LIKE 'pg_temp_%'`

	queryDBColumnAvgWidths = `SELECT
	COALESCE(schemaname::text, '') AS schema_name,
	COALESCE(tablename::text, '') AS table_name,
	COALESCE(attname::text, '') AS column_name,
	GREATEST(ROUND(COALESCE(avg_width, 0)::double precision * (1.0 - LEAST(GREATEST(COALESCE(null_frac, 0.0), 0.0), 1.0)))::int, 1) AS avg_width
FROM pg_catalog.pg_stats
WHERE schemaname <> 'pg_catalog'
  AND schemaname <> 'information_schema'
  AND avg_width > 0
  AND COALESCE(null_frac, 0.0) < 1.0`
)

func allCatalogQueries() map[string]string {
	return map[string]string{
		"server_version":            queryServerVersion,
		"server_audit_legacy":       queryServerAuditLegacy,
		"server_audit":              queryServerAudit,
		"database_audit":            queryDatabaseAudit,
		"schema_privileges":         querySchemaPrivileges,
		"table_write_privs_legacy":  queryTableWritePrivilegesLegacy,
		"table_write_privs":         queryTableWritePrivileges,
		"databases":                 queryDatabases,
		"databases_low_impact":      queryDatabasesLowImpact,
		"pg_database_sizes":         queryPGDatabaseSizes,
		"roles":                     queryRoles,
		"role_memberships":          queryRoleMemberships,
		"role_memberships_legacy":   queryRoleMembershipsLegacy,
		"database_acl":              queryDatabaseACL,
		"sessions":                  querySessions,
		"db_objects_legacy":         queryDBObjectsLegacy,
		"db_objects":                queryDBObjects,
		"db_columns_legacy":         queryDBColumnsLegacy,
		"db_columns":                queryDBColumns,
		"db_check_constraints":      queryDBCheckConstraints,
		"db_enum_values":            queryDBEnumValues,
		"db_foreign_keys":           queryDBForeignKeys,
		"db_routines_legacy":        queryDBRoutinesLegacy,
		"db_routines":               queryDBRoutines,
		"db_triggers":               queryDBTriggers,
		"db_foreign_servers":        queryDBForeignServers,
		"db_user_mappings":          queryDBUserMappings,
		"db_table_permissions":      queryDBTablePermissions,
		"db_schema_permissions":     queryDBSchemaPermissions,
		"db_column_permissions":     queryDBColumnPermissions,
		"db_routine_permissions":    queryDBRoutinePermissions,
		"db_schema_fingerprint":     queryDBSchemaFingerprint,
		"activity_settings":         queryActivitySettings,
		"db_function_stats":         queryDBFunctionStats,
		"cron_probe":                queryCronProbe,
		"cron_jobs":                 queryCronJobs,
		"cron_run_history":          queryCronRunHistory,
		"pg_usage_server":           queryPGUsageServer,
		"pg_table_usage_16":         queryPGTableUsage16,
		"pg_table_usage_legacy":     queryPGTableUsageLegacy,
		"db_object_sizes":           queryDBObjectSizes,
		"db_column_avg_widths":      queryDBColumnAvgWidths,
	}
}
