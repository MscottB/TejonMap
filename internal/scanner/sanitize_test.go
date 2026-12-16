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
			input:    "EXEC sp_addlinkedsrvlogin @rmtsrvname='LS', @rmtpassword=N'LinkPass!', @rmtuser='sa'; passwd=pw1 pass=pw2 apikey=ak1 api_key=ak2 access_key=ack3 bypass=ok",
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
			input:    "AccountKey=AzKey999; sig=SasSig888 secret_key='SecKey777' private_key='PrivKey666' passphrase='Phrase555'",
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
