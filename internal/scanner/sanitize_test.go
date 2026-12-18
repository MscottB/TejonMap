package scanner

import (
	"reflect"
	"strings"
	"testing"
)

func TestSanitizeSecrets(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		absent   []string
		contains string
	}{
		{
			name:     "dblink_password",
			input:    "SELECT * FROM dblink('host=10.0.0.5 dbname=erp user=ro password=SuperSecret123') AS t(id int)",
			absent:   []string{"SuperSecret123"},
			contains: "password=***REDACTED***')",
		},
		{
			name:     "openrowset_pwd",
			input:    "SELECT * FROM OPENROWSET('SQLNCLI', 'Server=srv;Uid=sa;Pwd=Pass!;', 'SELECT 1')",
			absent:   []string{"Pass!"},
			contains: "Pwd=***REDACTED***;",
		},
		{
			name:     "secret_and_token",
			input:    "Server=srv;Client_Secret=mySecretVal;Access_Token=\"tok123\";Database=erp",
			absent:   []string{"mySecretVal", "tok123"},
			contains: "***REDACTED***",
		},
		{
			name:     "quoted_password",
			input:    "host=10.0.0.5 password='my space secret' dbname=erp",
			absent:   []string{"my space secret"},
			contains: "password='***REDACTED***'",
		},
		{
			name:     "non_secret_preserved",
			input:    "host=10.0.0.5 dbname=erp user=ro password_policy=strict",
			absent:   nil,
			contains: "password_policy=strict",
		},
		{
			name:     "n_and_e_string_literal_prefixes",
			input:    "PASSWORD = N'S3cretN' AND pwd = n'S3cretLower' AND secret = E'S3cret\\'E' AND token = e'S3cretELower'",
			absent:   []string{"S3cretN", "S3cretLower", "S3cret\\'E", "S3cretELower"},
			contains: "PASSWORD = N'***REDACTED***' AND pwd = n'***REDACTED***' AND secret = E'***REDACTED***' AND token = e'***REDACTED***'",
		},
		{
			name:     "extended_secret_keys",
			input:    "EXEC sp_addlinkedsrvlogin @rmtsrvname='LS', @rmtpassword=N'LinkPass!', @rmtuser='sa'; passwd=pw1 pass=pw2 apikey='ak1' api_key='ak2' access_key=ack3 bypass=ok",
			absent:   []string{"LinkPass!", "pw1", "pw2", "ak1", "ak2", "ack3"},
			contains: "@rmtpassword=N'***REDACTED***'",
		},
		{
			name:     "extended_keys_preserve_bypass_and_password_policy",
			input:    "bypass=true password_policy=strict passport=12345",
			absent:   []string{"***REDACTED***"},
			contains: "bypass=true password_policy=strict passport=12345",
		},
		{
			name:     "sql_password_clause_pg",
			input:    `CREATE ROLE app_ro WITH LOGIN PASSWORD 'PgRoleSecret'; CREATE ROLE r2 PASSWORD N'TSqlRoleSecret'; CREATE USER MAPPING FOR app SERVER s OPTIONS (user 'u', password "QuotedSecret");`,
			absent:   []string{"PgRoleSecret", "TSqlRoleSecret", "QuotedSecret"},
			contains: `PASSWORD '***REDACTED***'; CREATE ROLE r2 PASSWORD N'***REDACTED***';`,
		},
		{
			name:     "sql_select_password_column_untouched",
			input:    "SELECT password, password_hash FROM dbo.users WHERE password IS NOT NULL",
			absent:   []string{"***REDACTED***"},
			contains: "SELECT password, password_hash FROM dbo.users",
		},
		{
			name:     "oracle_identified_by_quoted_and_bare",
			input:    `CREATE DATABASE LINK lk_ora CONNECT TO app IDENTIFIED BY 'OraQuoted!' USING 'TNS'; CREATE USER u IDENTIFIED BY OraBare99 DEFAULT TABLESPACE ts;`,
			absent:   []string{"OraQuoted!", "OraBare99"},
			contains: `IDENTIFIED BY '***REDACTED***' USING 'TNS'; CREATE USER u IDENTIFIED BY ***REDACTED*** DEFAULT`,
		},
		{
			name:     "uri_userinfo_credentials",
			input:    "pg='postgres://ro_user:PgUriSecret!@10.0.0.5:5432/erp' pgl='postgresql://adm:my:colon@db.local/app' mssql='sqlserver://sa:MsPass@10.0.0.10:1433' mysql='mysql://u:mPass@10.0.0.11/db' web='https://svc:HttpTok@api.corp.local/v1' plain='http://user:HttpPlain@10.0.0.12:8080/hook'",
			absent:   []string{"PgUriSecret!", "my:colon", "MsPass", "mPass", "HttpTok", "HttpPlain"},
			contains: "postgres://ro_user:***REDACTED***@10.0.0.5:5432/erp",
		},
		{
			name:     "windows_paths_emails_and_port_urls_untouched",
			input:    `path=C:\Users\admin\backups\erp.bak email=alice@example.com url=https://api.example.com:8443/v1/users?email=bob@corp.com`,
			absent:   []string{"***REDACTED***"},
			contains: `C:\Users\admin\backups\erp.bak email=alice@example.com url=https://api.example.com:8443/v1/users?email=bob@corp.com`,
		},
		{
			name:     "positional_openrowset",
			input:    "SELECT * FROM OPENROWSET('SQLNCLI', '10.0.0.55';'sa';'PositionalPass!123', 'SELECT 1')",
			absent:   []string{"PositionalPass!123"},
			contains: "OPENROWSET('SQLNCLI', '10.0.0.55';'sa';'***REDACTED***', 'SELECT 1')",
		},
		{
			name:     "positional_openrowset_n_prefix_and_escaped_quote",
			input:    "SELECT * FROM OPENROWSET(N'SQLNCLI', N'10.0.0.55';N'sa';N'Pos''Pass99', N'SELECT 1')",
			absent:   []string{"Pos''Pass99"},
			contains: "OPENROWSET(N'SQLNCLI', N'10.0.0.55';N'sa';N'***REDACTED***', N'SELECT 1')",
		},
		{
			name:     "json_and_yaml_secrets_redacted",
			input:    `{"password": "JsonSecret!", "api_key": "JsonKey1"}` + "\n" + `password: YamlSecret!` + "\n" + `secret: "YamlSecret2"`,
			absent:   []string{"JsonSecret!", "JsonKey1", "YamlSecret!", "YamlSecret2"},
			contains: `"password": "***REDACTED***"`,
		},
		{
			name:     "tsql_variables_and_function_calls_not_redacted",
			input:    "SELECT 1 FROM dbo.Auth WHERE token = @t AND password = COALESCE(@p, '') AND secret = HASHBYTES('SHA2_256', @s)",
			absent:   []string{"***REDACTED***"},
			contains: "token = @t AND password = COALESCE(@p, '')",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeSecrets(tc.input)
			for _, bad := range tc.absent {
				if strings.Contains(got, bad) {
					t.Fatalf("SanitizeSecrets leaked %q in %q", bad, got)
				}
			}
			if !strings.Contains(got, tc.contains) {
				t.Fatalf("expected %q to contain %q", got, tc.contains)
			}
		})
	}
}

func TestSanitizeFDWOptions(t *testing.T) {
	orig := map[string]string{
		"host":         "10.0.0.9",
		"dbname":       "ventas",
		"password":     "pgPass99",
		"pwd":          "altPass",
		"secret":       "topSecret",
		"token":        "tokABC",
		"sslpassword":  "certPass",
		"conninfo":     "host=10.0.0.9 password=embeddedSecret",
	}
	origCopy := map[string]string{}
	for k, v := range orig {
		origCopy[k] = v
	}

	got := SanitizeFDWOptions(orig)

	// Input map must not be mutated.
	if !reflect.DeepEqual(orig, origCopy) {
		t.Fatalf("SanitizeFDWOptions mutated input map")
	}

	for _, key := range []string{"password", "pwd", "secret", "token", "sslpassword"} {
		if got[key] != "***REDACTED***" {
			t.Fatalf("expected key %q to be ***REDACTED***, got %q", key, got[key])
		}
	}
	if got["host"] != "10.0.0.9" || got["dbname"] != "ventas" {
		t.Fatalf("non-secret options altered: %+v", got)
	}
	if strings.Contains(got["conninfo"], "embeddedSecret") || !strings.Contains(got["conninfo"], "***REDACTED***") {
		t.Fatalf("expected embedded secret in conninfo to be redacted, got %q", got["conninfo"])
	}
}

func TestSanitizeSecretsD5ExtendedPatterns(t *testing.T) {
	redactedCases := []struct {
		name     string
		input    string
		absent   []string
		contains string
	}{
		{
			name:     "mysql_identified_with_plugin_by",
			input:    "CREATE USER a IDENTIFIED WITH mysql_native_password BY 'MySQLPlugSecret!'",
			absent:   []string{"MySQLPlugSecret!"},
			contains: "IDENTIFIED WITH mysql_native_password BY '***REDACTED***'",
		},
		{
			name:     "pg_dollar_quoted_password",
			input:    "ALTER ROLE r PASSWORD $$PgDollarSecret$$; ALTER ROLE r2 PASSWORD $pw$TaggedSecret$pw$",
			absent:   []string{"PgDollarSecret", "TaggedSecret"},
			contains: "PASSWORD $$***REDACTED***$$; ALTER ROLE r2 PASSWORD $pw$***REDACTED***$pw$",
		},
		{
			name:     "positional_sp_addlinkedsrvlogin",
			input:    "EXEC sp_addlinkedsrvlogin 'SRV','false',NULL,'sa','LinkedPosSecret!'",
			absent:   []string{"LinkedPosSecret!"},
			contains: "sp_addlinkedsrvlogin 'SRV','false',NULL,'sa','***REDACTED***'",
		},
		{
			name:     "xp_cmdshell_sqlcmd_p_flag",
			input:    "EXEC xp_cmdshell 'sqlcmd -S h -U sa -P CmdShellSecret!'",
			absent:   []string{"CmdShellSecret!"},
			contains: "sqlcmd -S h -U sa -P ***REDACTED***'",
		},
		{
			name:     "authorization_bearer_header",
			input:    "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.SuperToken\nAuthorization: Basic dXNlcjpwYXNz",
			absent:   []string{"eyJhbGciOiJIUzI1NiJ9.SuperToken", "dXNlcjpwYXNz"},
			contains: "Authorization: Bearer ***REDACTED***",
		},
		{
			name:     "azure_account_key_sig_secret_private_passphrase",
			input:    "AccountKey=AzKey999; https://acct.blob.core.windows.net/c?sv=2022&sig=SasSig888 secret_key='SecKey777' private_key='PrivKey666' passphrase='Phrase555'",
			absent:   []string{"AzKey999", "SasSig888", "SecKey777", "PrivKey666", "Phrase555"},
			contains: "AccountKey=***REDACTED***;",
		},
		{
			name:     "insert_cfg_kv_password",
			input:    "INSERT INTO cfg VALUES ('smtp_password','SmtpPass444')",
			absent:   []string{"SmtpPass444"},
			contains: "VALUES ('smtp_password','***REDACTED***')",
		},
	}

	for _, tc := range redactedCases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeSecrets(tc.input)
			for _, bad := range tc.absent {
				if strings.Contains(got, bad) {
					t.Fatalf("SanitizeSecrets leaked %q in %q", bad, got)
				}
			}
			if !strings.Contains(got, tc.contains) {
				t.Fatalf("expected %q to contain %q", got, tc.contains)
			}
		})
	}

	// Normal texts that MUST NOT be altered by SanitizeSecrets.
	unchangedCases := []string{
		"SELECT signal, signature, passport, password_policy FROM dbo.cfg WHERE password_policy = 'strict'",
		"INSERT INTO cfg VALUES ('password_policy', 'strict')",
		"SELECT 'bearer of news' AS msg, -P AS neg_p FROM dbo.metrics",
		"SELECT id, design FROM dbo.items WHERE design = 'clean' AND token_type = 'jwt'",
	}
	for _, raw := range unchangedCases {
		if got := SanitizeSecrets(raw); got != raw {
			t.Fatalf("normal text was altered:\n in: %s\nout: %s", raw, got)
		}
	}
}

func TestSanitizeSecretsPR2F11(t *testing.T) {
	secretCases := []struct {
		name     string
		input    string
		absent   []string
		contains string
	}{
		{
			name:     "declare_pwd_varchar",
			input:    "DECLARE @pwd varchar(20) = 'DeclPwd01'",
			absent:   []string{"DeclPwd01"},
			contains: "DECLARE @pwd varchar(20) = '***REDACTED***'",
		},
		{
			name:     "declare_password_nvarchar_n",
			input:    "DECLARE @password nvarchar(50) = N'DeclNPwd02'",
			absent:   []string{"DeclNPwd02"},
			contains: "DECLARE @password nvarchar(50) = N'***REDACTED***'",
		},
		{
			name:     "insert_into_password_column",
			input:    "INSERT INTO t(password) VALUES ('InsPass03')",
			absent:   []string{"InsPass03"},
			contains: "INSERT INTO t(password) VALUES ('***REDACTED***')",
		},
		{
			name:     "insert_into_multi_columns_password",
			input:    "INSERT INTO dbo.users (username, smtp_password, role) VALUES ('alice', N'InsMulti04', 'admin')",
			absent:   []string{"InsMulti04"},
			contains: "VALUES ('alice', N'***REDACTED***', 'admin')",
		},
		{
			name:     "update_cfg_where_smtp_password",
			input:    "UPDATE cfg SET value='UpdSmtp05' WHERE name='smtp_password'",
			absent:   []string{"UpdSmtp05"},
			contains: "SET value='***REDACTED***' WHERE name='smtp_password'",
		},
		{
			name:     "set_password_for_user",
			input:    "SET PASSWORD FOR u = 'SetPwd06'",
			absent:   []string{"SetPwd06"},
			contains: "SET PASSWORD FOR u = '***REDACTED***'",
		},
		{
			name:     "set_password_func",
			input:    "SET PASSWORD = PASSWORD('SetPwdFn07')",
			absent:   []string{"SetPwdFn07"},
			contains: "SET PASSWORD = PASSWORD('***REDACTED***')",
		},
		{
			name:     "identified_via_using",
			input:    "CREATE USER u IDENTIFIED VIA mysql_native_password USING 'ViaPass08'",
			absent:   []string{"ViaPass08"},
			contains: "IDENTIFIED VIA mysql_native_password USING '***REDACTED***'",
		},
		{
			name:     "identified_with_as",
			input:    "CREATE USER u IDENTIFIED WITH caching_sha2_password AS 'WithAsPass09'",
			absent:   []string{"WithAsPass09"},
			contains: "IDENTIFIED WITH caching_sha2_password AS '***REDACTED***'",
		},
		{
			name:     "exec_sp_addlogin",
			input:    "EXEC sp_addlogin 'u','AddLoginPass10'",
			absent:   []string{"AddLoginPass10"},
			contains: "sp_addlogin 'u','***REDACTED***'",
		},
		{
			name:     "exec_sp_password",
			input:    "EXEC sp_password NULL,'SpPass11','u'",
			absent:   []string{"SpPass11"},
			contains: "sp_password NULL,'***REDACTED***','u'",
		},
		{
			name:     "exec_sp_password_old_and_new",
			input:    "EXEC sp_password 'OldPass11a','NewPass11b','u'",
			absent:   []string{"OldPass11a", "NewPass11b"},
			contains: "sp_password '***REDACTED***','***REDACTED***','u'",
		},
		{
			name:     "pgpassword_env",
			input:    "PGPASSWORD=PgEnvPass12 psql -h 10.0.0.5 -U ro",
			absent:   []string{"PgEnvPass12"},
			contains: "PGPASSWORD=***REDACTED*** psql",
		},
		{
			name:     "net_use_unc_password",
			input:    `EXEC xp_cmdshell 'net use \\filesrv\share NetUsePass13 /user:CORP\svc'`,
			absent:   []string{"NetUsePass13"},
			contains: `net use \\filesrv\share ***REDACTED*** /user:CORP\svc`,
		},
		{
			name:     "x_api_key_header",
			input:    "X-Api-Key: HeaderApiKey14\nAccept: application/json",
			absent:   []string{"HeaderApiKey14"},
			contains: "X-Api-Key: ***REDACTED***",
		},
		{
			name:     "cookie_session_header",
			input:    "Cookie: session=CookieSecret15; theme=dark",
			absent:   []string{"CookieSecret15"},
			contains: "Cookie: session=***REDACTED***",
		},
		{
			name:     "known_prefix_tokens",
			input:    "a='sk-proj-TestSecretKey123456' b='ghp_1234567890abcdef123456' c='xoxb-1234567890-abcdef12' d='AKIAIOSFODNN7EXAMPLE' e='eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U'",
			absent:   []string{"sk-proj-TestSecretKey123456", "ghp_1234567890abcdef123456", "xoxb-1234567890-abcdef12", "AKIAIOSFODNN7EXAMPLE", "eyJhbGciOiJIUzI1NiJ9"},
			contains: "***REDACTED***",
		},
		{
			name:     "plpgsql_colon_equals_password",
			input:    "v_password := 'PlPgSqlPass16';",
			absent:   []string{"PlPgSqlPass16"},
			contains: "v_password := '***REDACTED***';",
		},
		{
			name:     "spanish_contrasena_and_clave",
			input:    "contraseña = 'EspPass17a' AND clave = 'EspClave17b'",
			absent:   []string{"EspPass17a", "EspClave17b"},
			contains: "contraseña = '***REDACTED***' AND clave = '***REDACTED***'",
		},
		{
			name:     "strict_literal_keys_with_literals_redacted",
			input:    "WHERE token = 'TokLit18' AND sig = 998877 AND secret_key = 'SecLit18' AND api_key = 'ApiLit18' AND url = 'https://blob.local/x?sv=2022&sig=SasSig18'",
			absent:   []string{"TokLit18", "998877", "SecLit18", "ApiLit18", "SasSig18"},
			contains: "token = '***REDACTED***' AND sig = ***REDACTED***",
		},
	}

	for _, tc := range secretCases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeSecrets(tc.input)
			for _, bad := range tc.absent {
				if strings.Contains(got, bad) {
					t.Fatalf("F11 leaked %q in:\n  in:  %s\n  out: %s", bad, tc.input, got)
				}
			}
			if !strings.Contains(got, tc.contains) {
				t.Fatalf("F11 expected %q in:\n  in:  %s\n  out: %s", tc.contains, tc.input, got)
			}
		})
	}

	// Normal SQL that MUST stay byte-for-byte intact (no ContentHash drift).
	normalSQL := []string{
		"SELECT * FROM dbo.A a JOIN dbo.B b ON a.token = b.token WHERE a.sig = b.sig AND secret_key = k.secret_key",
		"SELECT * FROM dbo.Users u JOIN dbo.Keys k ON u.api_key = k.api_key AND u.clave = k.clave",
		"SELECT * FROM dbo.Auth WHERE token = prev_token AND token=prev_token AND sig = expected_sig AND secret_key = stored_key AND api_key = app_key AND clave = otra_clave",
		"SELECT * FROM dbo.Users a JOIN dbo.History b ON a.password = b.password WHERE a.secret = b.secret",
		"SELECT clave_producto, clave_primaria, password_policy, password_hash, token_type FROM dbo.cfg WHERE password_policy = 'strict'",
		"INSERT INTO dbo.cfg (password_policy, clave_producto) VALUES ('strict', 'PRD-01')",
		"UPDATE dbo.cfg SET value = 'strict' WHERE name = 'password_policy'",
		`EXEC xp_cmdshell 'net use \\filesrv\share /delete'`,
		"SELECT 'SK-01' AS sku_code, 'normal text' AS msg",
	}
	for _, raw := range normalSQL {
		if got := SanitizeSecrets(raw); got != raw {
			t.Fatalf("F11 normal SQL was altered:\n  in:  %s\n  out: %s", raw, got)
		}
	}
}
