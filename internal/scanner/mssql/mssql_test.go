package mssql

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/microsoft/go-mssqldb/msdsn"

	"tejonmap/internal/scanner"
	"tejonmap/internal/storage"
)

func TestBuildDSNModes(t *testing.T) {
	cases := []struct {
		name           string
		cfg            scanner.ServerConfig
		wantSubstrings []string
		wantErr        bool
		checkParsed    func(t *testing.T, p msdsn.Config)
	}{
		{
			name: "sql_auth_default",
			cfg: scanner.ServerConfig{
				Host:      "sql-prod.corp.local",
				Port:      1433,
				DefaultDB: "ERP",
				AuthMode:  storage.AuthSQL,
				Username:  "tejonmap_ro",
				Password:  "s3cr3t;pass",
				TLSMode:   storage.TLSTrue,
			},
			wantSubstrings: []string{
				"ApplicationIntent=ReadOnly",
				"app name=TejonMap_RO",
				"database=ERP",
				"encrypt=true",
				"TrustServerCertificate=false",
			},
			checkParsed: func(t *testing.T, p msdsn.Config) {
				if p.Host != "sql-prod.corp.local" || p.Port != 1433 {
					t.Fatalf("unexpected host/port: %s:%d", p.Host, p.Port)
				}
				if p.Database != "ERP" || p.User != "tejonmap_ro" || p.Password != "s3cr3t;pass" {
					t.Fatalf("unexpected credentials/db: db=%q user=%q", p.Database, p.User)
				}
				if !p.ReadOnlyIntent || p.AppName != "TejonMap_RO" {
					t.Fatalf("unexpected ReadOnlyIntent=%v AppName=%q", p.ReadOnlyIntent, p.AppName)
				}
			},
		},
		{
			name: "windows_sspi_named_instance",
			cfg: scanner.ServerConfig{
				Host:         "HOST",
				InstanceName: "INSTANCE",
				AuthMode:     storage.AuthWindowsSSPI,
				TLSMode:      storage.TLSDisable,
			},
			wantSubstrings: []string{
				`HOST\INSTANCE`,
				"ApplicationIntent=ReadOnly",
				"app name=TejonMap_RO",
				"authenticator=winsspi",
				"encrypt=disable",
			},
			checkParsed: func(t *testing.T, p msdsn.Config) {
				if p.Host != "HOST" || p.Instance != "INSTANCE" {
					t.Fatalf("unexpected named instance: host=%q instance=%q", p.Host, p.Instance)
				}
				if p.Database != "master" {
					t.Fatalf("expected default database=master for ApplicationIntent=ReadOnly, got %q", p.Database)
				}
				if p.Parameters["authenticator"] != "winsspi" {
					t.Fatalf("expected authenticator=winsspi, got %q", p.Parameters["authenticator"])
				}
			},
		},
		{
			name: "windows_ntlm_legacy_tls10",
			cfg: scanner.ServerConfig{
				Host:            "10.0.0.15",
				DefaultDB:       "Ventas",
				AuthMode:        storage.AuthWindowsNTLM,
				Username:        `DOMINIO\usuario`,
				Password:        "ntlmPass!",
				TLSMode:         storage.TLSLegacyTLS10,
				TrustServerCert: true,
			},
			wantSubstrings: []string{
				"ApplicationIntent=ReadOnly",
				"app name=TejonMap_RO",
				`DOMINIO\usuario`,
				"authenticator=ntlm",
				"TrustServerCertificate=true",
				"tlsmin=1.0",
			},
			checkParsed: func(t *testing.T, p msdsn.Config) {
				if p.User != `DOMINIO\usuario` || p.Password != "ntlmPass!" {
					t.Fatalf("unexpected NTLM user/pass: %q", p.User)
				}
				if p.Parameters["authenticator"] != "ntlm" {
					t.Fatalf("expected authenticator=ntlm, got %q", p.Parameters["authenticator"])
				}
				if p.TLSConfig == nil || p.TLSConfig.MinVersion != tls.VersionTLS10 {
					t.Fatalf("expected tls.VersionTLS10 MinVersion, got %+v", p.TLSConfig)
				}
				if !p.TrustServerCertificate {
					t.Fatalf("expected TrustServerCertificate=true")
				}
			},
		},
		{
			name: "strict_tls",
			cfg: scanner.ServerConfig{
				Host:            "sql-strict.corp.local",
				AuthMode:        storage.AuthSQL,
				Username:        "ro",
				Password:        "pw",
				TLSMode:         storage.TLSStrict,
				TrustServerCert: true, // strict forces verification
			},
			wantSubstrings: []string{
				"ApplicationIntent=ReadOnly",
				"app name=TejonMap_RO",
				"encrypt=strict",
				"TrustServerCertificate=false",
			},
			checkParsed: func(t *testing.T, p msdsn.Config) {
				if p.Encryption != msdsn.EncryptionStrict || p.TrustServerCertificate {
					t.Fatalf("expected strict TLS with TrustServerCertificate=false, got enc=%v trust=%v", p.Encryption, p.TrustServerCertificate)
				}
			},
		},
		{
			name: "ntlm_without_domain_fails",
			cfg: scanner.ServerConfig{
				Host:     "10.0.0.15",
				AuthMode: storage.AuthWindowsNTLM,
				Username: "usuario_sin_dominio",
			},
			wantErr: true,
		},
		{
			name: "empty_tls_mode_defaults_to_tls_true",
			cfg: scanner.ServerConfig{
				Host:     "sql-default-tls.corp.local",
				AuthMode: storage.AuthSQL,
				Username: "tejonmap_ro",
				Password: "pw",
			},
			wantSubstrings: []string{
				"encrypt=true",
				"TrustServerCertificate=false",
			},
			checkParsed: func(t *testing.T, p msdsn.Config) {
				if p.Encryption == msdsn.EncryptionOff || p.TrustServerCertificate {
					t.Fatalf("expected TLS enabled and verified by default, got enc=%v trust=%v", p.Encryption, p.TrustServerCertificate)
				}
			},
		},
		{
			name: "empty_tls_mode_with_trust_server_cert",
			cfg: scanner.ServerConfig{
				Host:            "sql-default-tls-trust.corp.local",
				AuthMode:        storage.AuthSQL,
				Username:        "tejonmap_ro",
				Password:        "pw",
				TrustServerCert: true,
			},
			wantSubstrings: []string{
				"encrypt=true",
				"TrustServerCertificate=true",
			},
			checkParsed: func(t *testing.T, p msdsn.Config) {
				if p.Encryption == msdsn.EncryptionOff || !p.TrustServerCertificate {
					t.Fatalf("expected encrypt=true with TrustServerCertificate=true, got enc=%v trust=%v", p.Encryption, p.TrustServerCertificate)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dsn, err := BuildDSN(tc.cfg)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (dsn=%q)", dsn)
				}
				return
			}
			if err != nil {
				t.Fatalf("BuildDSN failed: %v", err)
			}
			for _, sub := range tc.wantSubstrings {
				if !strings.Contains(dsn, sub) {
					t.Fatalf("expected DSN %q to contain %q", dsn, sub)
				}
			}
			parsed, err := msdsn.Parse(dsn)
			if err != nil {
				t.Fatalf("msdsn.Parse(%q) failed: %v", dsn, err)
			}
			if tc.checkParsed != nil {
				tc.checkParsed(t, parsed)
			}
		})
	}
}

func TestTestAndAuditPrecedenceAndLegacy2008R2(t *testing.T) {
	t.Run("amber_overrides_red_on_2008_r2", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
			return db, nil
		})

		mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
				AddRow("10.50.6000.34", "Standard Edition (64-bit)", "tejonmap_ro"),
		)
		mock.ExpectQuery(`IS_SRVROLEMEMBER`).WillReturnRows(
			sqlmock.NewRows([]string{"sysadmin", "serveradmin", "securityadmin", "dbcreator", "bulkadmin", "view_server_state", "view_any_definition", "control_server", "alter_any_login", "alter_any_database", "impersonate_any_login", "extra_elevated"}).
				AddRow(0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, ""), // missing VIEW SERVER STATE -> red
		)
		mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
				AddRow(0, 1, 0, 0, 0, 1, 1, 1, 1, 0, 0, 0, 0), // db_datawriter -> amber
		)

		cfg := scanner.ServerConfig{
			Host:      "legacy-sql",
			DefaultDB: "ERP",
			AuthMode:  storage.AuthSQL,
			Username:  "tejonmap_ro",
		}
		report, err := s.TestAndAudit(context.Background(), cfg)
		if err != nil {
			t.Fatalf("TestAndAudit failed: %v", err)
		}
		if report.Status != storage.AuditAmber {
			t.Fatalf("expected AuditStatus=%q (amber > red), got %q (issues=%+v)", storage.AuditAmber, report.Status, report.Issues)
		}
		if report.EngineMajorVersion != 10 {
			t.Fatalf("expected EngineMajorVersion=10 for 10.50.6000.34, got %d", report.EngineMajorVersion)
		}
		if strings.Contains(strings.ToUpper(report.RecommendedROScript), "CONNECT ANY DATABASE") {
			t.Fatalf("2008 R2 RO script must NOT contain CONNECT ANY DATABASE:\n%s", report.RecommendedROScript)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("clean_green_2019", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
			return db, nil
		})

		mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
				AddRow("15.0.2000.5", "Enterprise Edition", "tejonmap_ro"),
		)
		mock.ExpectQuery(`IS_SRVROLEMEMBER`).WillReturnRows(
			sqlmock.NewRows([]string{"sysadmin", "serveradmin", "securityadmin", "dbcreator", "bulkadmin", "view_server_state", "view_any_definition", "control_server", "alter_any_login", "alter_any_database", "impersonate_any_login", "extra_elevated"}).
				AddRow(0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, ""),
		)
		mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
				AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0),
		)

		cfg := scanner.ServerConfig{
			Host:      "sql-2019",
			DefaultDB: "ERP",
			AuthMode:  storage.AuthSQL,
			Username:  "tejonmap_ro",
		}
		report, err := s.TestAndAudit(context.Background(), cfg)
		if err != nil {
			t.Fatalf("TestAndAudit failed: %v", err)
		}
		if report.Status != storage.AuditGreen {
			t.Fatalf("expected AuditStatus=%q, got %q (issues=%+v)", storage.AuditGreen, report.Status, report.Issues)
		}
		if report.EngineMajorVersion != 15 {
			t.Fatalf("expected EngineMajorVersion=15, got %d", report.EngineMajorVersion)
		}
		if !strings.Contains(strings.ToUpper(report.RecommendedROScript), "CONNECT ANY DATABASE") {
			t.Fatalf("SQL Server 2019 RO script should include CONNECT ANY DATABASE:\n%s", report.RecommendedROScript)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("red_missing_view_server_state", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
			return db, nil
		})

		mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
				AddRow("14.0.1000.169", "Standard Edition", "tejonmap_ro"),
		)
		mock.ExpectQuery(`IS_SRVROLEMEMBER`).WillReturnRows(
			sqlmock.NewRows([]string{"sysadmin", "serveradmin", "securityadmin", "dbcreator", "bulkadmin", "view_server_state", "view_any_definition", "control_server", "alter_any_login", "alter_any_database", "impersonate_any_login", "extra_elevated"}).
				AddRow(0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, ""),
		)
		mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
				AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0),
		)

		report, err := s.TestAndAudit(context.Background(), scanner.ServerConfig{
			Host:      "sql-2017",
			DefaultDB: "ERP",
			AuthMode:  storage.AuthSQL,
			Username:  "tejonmap_ro",
		})
		if err != nil {
			t.Fatalf("TestAndAudit failed: %v", err)
		}
		if report.Status != storage.AuditRed {
			t.Fatalf("expected AuditStatus=%q, got %q", storage.AuditRed, report.Status)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet sqlmock expectations: %v", err)
		}
	})
}

func TestScanServerMetaGracefulMsdbDenied(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return db, nil
	})

	mock.ExpectQuery(`FROM sys\.databases`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
			AddRow("ERP", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 512.5, 130, "FULL", "MULTI_USER", false).
			AddRow("Archive_Offline", "OFFLINE", false, "sa", "SQL_Latin1_General_CP1_CI_AS", 100.0, 100, "SIMPLE", "MULTI_USER", false),
	)
	mock.ExpectQuery(`FROM sys\.server_principals`).WillReturnRows(
		sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "is_disabled", "is_sysadmin", "sid_hex"}).
			AddRow(1, "sa", "SQL_LOGIN", false, true, "0x01").
			AddRow(2, "tejonmap_ro", "SQL_LOGIN", false, false, "0x0102"),
	)
	mock.ExpectQuery(`FROM sys\.server_role_members`).WillReturnRows(
		sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}).
			AddRow(1, 3),
	)
	mock.ExpectQuery(`FROM sys\.server_permissions`).WillReturnRows(
		sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}).
			AddRow(2, "SERVER", "", "VIEW SERVER STATE", "GRANT"),
	)
	mock.ExpectQuery(`FROM sys\.servers`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "product", "provider", "data_source", "catalog", "is_data_access_enabled", "is_rpc_out_enabled"}).
			AddRow("LS_FINANZAS", "SQL Server", "SQLNCLI11", "10.0.0.50,1433", "Contabilidad", true, false),
	)
	mock.ExpectQuery(`FROM sys\.dm_exec_sessions`).WillReturnRows(
		sqlmock.NewRows([]string{"database_name", "login_name", "client_host", "client_ip", "app_name", "session_count"}).
			AddRow("ERP", "app_facturacion", "APP-HOST-01", "10.1.2.50", "FacturacionSvc", 3),
	)
	mock.ExpectQuery(`FROM msdb\.dbo\.sysjobsteps`).WillReturnError(
		errors.New("mssql: The SELECT permission was denied on the object 'sysjobsteps', database 'msdb', schema 'dbo'."),
	)

	meta, err := s.ScanServerMeta(context.Background(), scanner.ServerConfig{
		ID:       "srv-1",
		Host:     "10.0.0.10",
		AuthMode: storage.AuthSQL,
		Username: "tejonmap_ro",
	})
	if err != nil {
		t.Fatalf("ScanServerMeta should degrade gracefully on msdb denial, got err: %v", err)
	}
	if len(meta.Databases) != 2 || !meta.Databases[0].Accessible || meta.Databases[1].Accessible {
		t.Fatalf("unexpected databases accessibility: %+v", meta.Databases)
	}
	if len(meta.ExternalLinks) != 1 || meta.ExternalLinks[0].Name != "LS_FINANZAS" || meta.ExternalLinks[0].TargetHost != "10.0.0.50" {
		t.Fatalf("expected 1 linked server LS_FINANZAS, got %+v", meta.ExternalLinks)
	}
	if len(meta.Sessions) != 1 || meta.Sessions[0].AppName != "FacturacionSvc" || meta.Sessions[0].SessionCount != 3 {
		t.Fatalf("expected 1 session snapshot, got %+v", meta.Sessions)
	}
	if len(meta.Warnings) == 0 {
		t.Fatalf("expected non-empty Warnings when msdb.dbo.sysjobsteps fails")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}

func TestScanDatabaseEncryptedModulesAndLimits(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return db, nil
	})

	const prefix = `^SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; `

	mock.ExpectQuery(prefix + `.*FROM sys\.objects`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "type_code", "row_estimate", "description", "is_encrypted", "view_def"}).
			AddRow("dbo", "Pedidos", "U", int64(1500), "Tabla maestra de pedidos", false, "").
			AddRow("dbo", "Clientes", "U", int64(200), "", false, "").
			AddRow("dbo", "v_PedidosActivos", "V", int64(0), "", false, "CREATE VIEW dbo.v_PedidosActivos AS SELECT 1 AS id"),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.columns`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "ordinal_pos", "column_name", "data_type", "max_length", "precision", "scale", "is_nullable", "is_pk", "default_expr", "description"}).
			AddRow("dbo", "Pedidos", 1, "PedidoID", "int", 4, 10, 0, false, true, "", "PK autoincremental").
			AddRow("dbo", "Pedidos", 2, "Estado", "varchar", 20, 0, 0, false, false, "('P')", "Estado del pedido"),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.check_constraints`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "column_name", "constraint_name", "definition"}).
			AddRow("dbo", "Pedidos", "Estado", "CK_Pedidos_Estado", "([Estado]='C' OR [Estado]='P')"),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.foreign_keys`).WillReturnRows(
		sqlmock.NewRows([]string{"constraint_name", "src_schema", "src_table", "src_column", "dst_schema", "dst_table", "dst_column"}).
			AddRow("FK_Pedidos_Clientes", "dbo", "Pedidos", "ClienteID", "dbo", "Clientes", "ClienteID"),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.sql_modules`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "type_code", "definition", "description", "parent_schema", "parent_table", "is_instead_of", "has_ins", "has_upd", "has_del"}).
			AddRow("dbo", "sp_Oculto", "P", nil, "", "", "", false, 0, 0, 0).
			AddRow("dbo", "sp_SyncRemoto", "P",
				"CREATE PROCEDURE dbo.sp_SyncRemoto AS SELECT * FROM OPENROWSET('SQLNCLI', 'Server=10.0.0.88;Uid=sa;Pwd=SuperSecret99;', 'SELECT 1')",
				"Sincroniza datos externos", "", "", false, 0, 0, 0),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.parameters`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "routine_name", "param_name", "data_type", "max_length", "precision", "scale", "is_output"}).
			AddRow("dbo", "sp_SyncRemoto", "@Desde", "datetime2", 8, 27, 3, false),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.synonyms`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "base_object_name"}).
			AddRow("dbo", "syn_Clientes", "[SRV_CRM].[CRM].[dbo].[Clientes]"),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.database_principals`).WillReturnRows(
		sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "sid_hex"}).
			AddRow(1, "dbo", "SQL_USER", "0x01").
			AddRow(16384, "db_datareader", "DATABASE_ROLE", ""),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.database_role_members`).WillReturnRows(
		sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}).
			AddRow(1, 16384),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.database_permissions`).WillReturnRows(
		sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}).
			AddRow(1, "OBJECT_OR_COLUMN", "Pedidos", "SELECT", "GRANT"),
	)

	snap, err := s.ScanDatabase(context.Background(), scanner.ServerConfig{
		ID:       "srv-1",
		Host:     "10.0.0.10",
		AuthMode: storage.AuthSQL,
		Username: "tejonmap_ro",
	}, "ERP")
	if err != nil {
		t.Fatalf("ScanDatabase failed: %v", err)
	}

	if len(snap.Objects) != 3 {
		t.Fatalf("expected 3 objects, got %d", len(snap.Objects))
	}
	if len(snap.ForeignKeys) != 1 || snap.ForeignKeys[0].ConstraintName != "FK_Pedidos_Clientes" {
		t.Fatalf("expected FK_Pedidos_Clientes, got %+v", snap.ForeignKeys)
	}
	if len(snap.ExternalLinks) != 1 || snap.ExternalLinks[0].LinkType != "synonym" || snap.ExternalLinks[0].TargetHost != "SRV_CRM" || snap.ExternalLinks[0].TargetDB != "CRM" {
		t.Fatalf("expected synonym external link to SRV_CRM/CRM, got %+v", snap.ExternalLinks)
	}
	if len(snap.Principals) != 2 || len(snap.Memberships) != 1 || len(snap.Permissions) != 1 {
		t.Fatalf("expected DB security metadata, got principals=%d memberships=%d perms=%d", len(snap.Principals), len(snap.Memberships), len(snap.Permissions))
	}
	if snap.Objects[0].Description != "Tabla maestra de pedidos" || snap.Objects[0].RowEstimate != 1500 {
		t.Fatalf("unexpected first object: %+v", snap.Objects[0])
	}
	if len(snap.Columns) != 2 {
		t.Fatalf("expected 2 columns, got %d", len(snap.Columns))
	}
	estadoCol := snap.Columns[1]
	if estadoCol.DataType != "varchar(20)" {
		t.Fatalf("expected varchar(20), got %q", estadoCol.DataType)
	}
	if estadoCol.Description != "Estado del pedido" {
		t.Fatalf("expected MS_Description on column, got %q", estadoCol.Description)
	}
	if !strings.Contains(estadoCol.CheckOrEnumValues, "[Estado]='C'") {
		t.Fatalf("expected CHECK constraint on Estado column, got %q", estadoCol.CheckOrEnumValues)
	}

	if len(snap.Routines) != 2 {
		t.Fatalf("expected 2 routines, got %d", len(snap.Routines))
	}
	var encryptedRt, openrowsetRt *storage.RoutineRecord
	for i := range snap.Routines {
		switch snap.Routines[i].Name {
		case "sp_Oculto":
			encryptedRt = &snap.Routines[i]
		case "sp_SyncRemoto":
			openrowsetRt = &snap.Routines[i]
		}
	}
	if encryptedRt == nil || !encryptedRt.IsEncrypted || encryptedRt.Definition != "" {
		t.Fatalf("expected sp_Oculto to have IsEncrypted=true and empty Definition, got %+v", encryptedRt)
	}
	if openrowsetRt == nil {
		t.Fatalf("missing sp_SyncRemoto routine")
	}
	if openrowsetRt.Signature != "(@Desde datetime2(3))" {
		t.Fatalf("expected signature (@Desde datetime2(3)), got %q", openrowsetRt.Signature)
	}
	if strings.Contains(openrowsetRt.Definition, "SuperSecret99") || !strings.Contains(openrowsetRt.Definition, "***REDACTED***") {
		t.Fatalf("expected OPENROWSET password scrubbed in routine definition, got %q", openrowsetRt.Definition)
	}
	if len(snap.CodeReferences) == 0 {
		t.Fatalf("expected OPENROWSET code reference parsed from sp_SyncRemoto")
	}
	for _, ref := range snap.CodeReferences {
		if strings.Contains(ref.TargetServerRaw, "SuperSecret99") || strings.Contains(ref.TargetDBRaw, "SuperSecret99") {
			t.Fatalf("secret leaked in code reference: %+v", ref)
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet sqlmock expectations: %v", err)
	}
}

func TestAllCatalogQueriesPassReadOnlyGuard(t *testing.T) {
	queries := allCatalogQueries()
	if len(queries) == 0 {
		t.Fatalf("allCatalogQueries returned empty slice")
	}
	for name, q := range queries {
		if err := scanner.ValidateReadOnlyQuery(q); err != nil {
			t.Fatalf("catalog query %q failed ValidateReadOnlyQuery: %v\nsql:\n%s", name, err, q)
		}
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	ro := scanner.WrapReadOnlyDB(db)
	ctx := context.Background()
	for _, badSQL := range []string{
		"DELETE FROM dbo.Pedidos",
		"UPDATE dbo.Pedidos SET Estado = 'X'",
		"EXEC sp_executesql N'SELECT 1'",
		"SELECT * INTO dbo.BackupPedidos FROM dbo.Pedidos",
	} {
		if _, err := ro.QueryContext(ctx, badSQL); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
			t.Fatalf("QueryContext(%q) expected ErrWriteQueryBlocked, got %v", badSQL, err)
		}
		if err := ro.QueryRowContext(ctx, badSQL).Err(); !errors.Is(err, scanner.ErrWriteQueryBlocked) {
			t.Fatalf("QueryRowContext(%q) expected ErrWriteQueryBlocked, got %v", badSQL, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("blocked queries must never touch sql.DB: %v", err)
	}
}

func TestAuditDatabaseAndParseProductVersion(t *testing.T) {
	for _, tc := range []struct {
		in    string
		major int
		minor int
	}{
		{"10.50.6000.34", 10, 50},
		{"15.0.2000.5", 15, 0},
		{"  16.0.1000.6 ", 16, 0},
		{"", 0, 0},
		{"invalid", 0, 0},
	} {
		maj, min := ParseProductVersion(tc.in)
		if maj != tc.major || min != tc.minor {
			t.Fatalf("ParseProductVersion(%q) = (%d, %d), want (%d, %d)", tc.in, maj, min, tc.major, tc.minor)
		}
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	var seenDB string
	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		seenDB = dbName
		return db, nil
	})

	mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
			AddRow("12.0.5000.0", "Standard Edition", "tejonmap_ro"),
	)
	mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
			AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0),
	)

	rep, err := s.AuditDatabase(context.Background(), scanner.ServerConfig{
		Host:     "sql-2014",
		AuthMode: storage.AuthSQL,
		Username: "tejonmap_ro",
	}, "Contabilidad")
	if err != nil {
		t.Fatalf("AuditDatabase failed: %v", err)
	}
	if seenDB != "Contabilidad" {
		t.Fatalf("expected AuditDatabase to open Contabilidad, got %q", seenDB)
	}
	if rep.Status != storage.AuditGreen || rep.EngineMajorVersion != 12 {
		t.Fatalf("unexpected AuditDatabase report: %+v", rep)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestControlServerSchemaWriteAndHardcodedROScript(t *testing.T) {
	t.Run("control_server_triggers_amber", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
			return db, nil
		})
		mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
				AddRow("15.0.2000.5", "Standard Edition", "erp_app"),
		)
		mock.ExpectQuery(`IS_SRVROLEMEMBER`).WillReturnRows(
			sqlmock.NewRows([]string{"sysadmin", "serveradmin", "securityadmin", "dbcreator", "bulkadmin", "view_server_state", "view_any_definition", "control_server", "alter_any_login", "alter_any_database", "impersonate_any_login", "extra_elevated"}).
				AddRow(0, 0, 0, 0, 0, 1, 1, 1, 0, 0, 0, ""),
		)
		mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
				AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0),
		)

		rep, err := s.TestAndAudit(context.Background(), scanner.ServerConfig{
			Host:      "sql-2019",
			DefaultDB: "ERP",
			AuthMode:  storage.AuthSQL,
			Username:  "erp_app",
		})
		if err != nil {
			t.Fatalf("TestAndAudit failed: %v", err)
		}
		if rep.Status != storage.AuditAmber {
			t.Fatalf("expected AuditAmber for CONTROL SERVER, got %q", rep.Status)
		}
		found := false
		for _, iss := range rep.Issues {
			if iss.Code == "EXCESSIVE_SERVER_PERMISSION" && iss.Severity == string(storage.AuditAmber) {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected EXCESSIVE_SERVER_PERMISSION issue, got %+v", rep.Issues)
		}
		if !strings.Contains(rep.RecommendedROScript, "[tejonmap_ro]") || strings.Contains(rep.RecommendedROScript, "erp_app") {
			t.Fatalf("RO script must target tejonmap_ro and never alter connected account erp_app:\n%s", rep.RecommendedROScript)
		}
		if !strings.Contains(strings.ToLower(rep.RecommendedROScript), "not altered") {
			t.Fatalf("RO script must explain audited account is not altered:\n%s", rep.RecommendedROScript)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})

	t.Run("schema_level_write_and_control_db_trigger_amber", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
			return db, nil
		})
		mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
				AddRow("15.0.2000.5", "Standard Edition", "erp_app"),
		)
		mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
			sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
				AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 1, 0),
		)

		rep, err := s.AuditDatabase(context.Background(), scanner.ServerConfig{
			Host:     "sql-2019",
			AuthMode: storage.AuthSQL,
			Username: "erp_app",
		}, "ERP")
		if err != nil {
			t.Fatalf("AuditDatabase failed: %v", err)
		}
		if rep.Status != storage.AuditAmber {
			t.Fatalf("expected AuditAmber for schema-level write, got %q", rep.Status)
		}
		found := false
		for _, iss := range rep.Issues {
			if iss.Code == "EXCESSIVE_DB_PERMISSION" && iss.Severity == string(storage.AuditAmber) {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected EXCESSIVE_DB_PERMISSION issue, got %+v", rep.Issues)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet expectations: %v", err)
		}
	})
}

func TestMSSQLScanFailedFlagsAndContextCancellation(t *testing.T) {
	t.Run("cancelled_context_returns_error_immediately", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		ctx, cancel := context.WithCancel(context.Background())
		mock.ExpectQuery(`FROM sys\.databases`).WillReturnRows(
			sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
				AddRow("ERP", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 10.0, 130, "FULL", "MULTI_USER", false),
		)
		// Cancel parent ctx right before optional query fails.
		mock.ExpectQuery(`FROM sys\.server_principals`).WillReturnError(errors.New("context canceled"))

		s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
			return db, nil
		})
		cancel()
		_, scanErr := s.ScanServerMeta(ctx, scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.10"})
		if !errors.Is(scanErr, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", scanErr)
		}
	})

	t.Run("optional_failures_set_failed_flags", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock.New: %v", err)
		}
		defer db.Close()

		mock.ExpectQuery(`FROM sys\.databases`).WillReturnRows(
			sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
				AddRow("ERP", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 10.0, 130, "FULL", "MULTI_USER", false),
		)
		mock.ExpectQuery(`FROM sys\.server_principals`).WillReturnError(errors.New("denied"))
		mock.ExpectQuery(`FROM sys\.servers`).WillReturnError(errors.New("denied"))
		mock.ExpectQuery(`FROM sys\.dm_exec_sessions`).WillReturnError(errors.New("denied"))
		mock.ExpectQuery(`FROM msdb\.dbo\.sysjobsteps`).WillReturnRows(
			sqlmock.NewRows([]string{"job_id", "job_name", "enabled", "step_id", "step_name", "subsystem", "database_name", "command"}),
		)

		s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
			return db, nil
		})
		meta, scanErr := s.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.10"})
		if scanErr != nil {
			t.Fatalf("expected non-fatal optional failures to succeed with flags, got %v", scanErr)
		}
		if !meta.PrincipalsFailed || !meta.PermissionsFailed || !meta.LinksFailed || !meta.SessionsFailed {
			t.Fatalf("expected failed flags set, got %+v", meta)
		}
	})
}

func TestScanServerMetaDistinctSessionIDsAcrossScans(t *testing.T) {
	currentTime := time.Date(2026, 12, 1, 23, 0, 0, 100000000, time.UTC)

	expectServerMeta := func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery(`FROM sys\.databases`).WillReturnRows(
			sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
				AddRow("ERP", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 10.0, 130, "FULL", "MULTI_USER", false),
		)
		mock.ExpectQuery(`FROM sys\.server_principals`).WillReturnRows(
			sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "is_disabled", "is_sysadmin", "sid_hex"}),
		)
		mock.ExpectQuery(`FROM sys\.server_role_members`).WillReturnRows(
			sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}),
		)
		mock.ExpectQuery(`FROM sys\.server_permissions`).WillReturnRows(
			sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}),
		)
		mock.ExpectQuery(`FROM sys\.servers`).WillReturnRows(
			sqlmock.NewRows([]string{"name", "product", "provider", "data_source", "catalog", "is_data_access_enabled", "is_rpc_out_enabled"}),
		)
		mock.ExpectQuery(`FROM sys\.dm_exec_sessions`).WillReturnRows(
			sqlmock.NewRows([]string{"database_name", "login_name", "client_host", "client_ip", "app_name", "session_count"}).
				AddRow("ERP", "app_facturacion", "APP-HOST-01", "10.1.2.50", "FacturacionSvc", 3),
		)
		mock.ExpectQuery(`FROM msdb\.dbo\.sysjobsteps`).WillReturnRows(
			sqlmock.NewRows([]string{"job_id", "job_name", "enabled", "step_id", "step_name", "subsystem", "database_name", "command"}),
		)
	}

	db1, mock1, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db1.Close()
	db2, mock2, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db2.Close()

	call := 0
	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		call++
		if call == 1 {
			return db1, nil
		}
		return db2, nil
	})
	s.now = func() time.Time { return currentTime }

	cfg := scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.10", AuthMode: storage.AuthSQL, Username: "tejonmap_ro"}

	expectServerMeta(mock1)
	meta1, err := s.ScanServerMeta(context.Background(), cfg)
	if err != nil {
		t.Fatalf("first ScanServerMeta failed: %v", err)
	}

	currentTime = currentTime.Add(5 * time.Second)
	expectServerMeta(mock2)
	meta2, err := s.ScanServerMeta(context.Background(), cfg)
	if err != nil {
		t.Fatalf("second ScanServerMeta failed: %v", err)
	}

	if len(meta1.Sessions) != 1 || len(meta2.Sessions) != 1 {
		t.Fatalf("expected 1 session in each scan, got %d and %d", len(meta1.Sessions), len(meta2.Sessions))
	}
	if meta1.Sessions[0].ID == meta2.Sessions[0].ID {
		t.Fatalf("expected distinct SessionSnapshotRecord.ID across scans at different timestamps, got identical %q", meta1.Sessions[0].ID)
	}
	if meta1.Sessions[0].CapturedAt == meta2.Sessions[0].CapturedAt {
		t.Fatalf("expected distinct CapturedAt values across scans, got %q", meta1.Sessions[0].CapturedAt)
	}
	if err := mock1.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet mock1 expectations: %v", err)
	}
	if err := mock2.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet mock2 expectations: %v", err)
	}
}

func TestScanDatabaseDistinctCodeRefIDsAcrossDBs(t *testing.T) {
	const prefix = `^SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; `

	expectDBScan := func(mock sqlmock.Sqlmock) {
		mock.ExpectQuery(prefix + `.*FROM sys\.objects`).WillReturnRows(
			sqlmock.NewRows([]string{"schema_name", "name", "type_code", "row_estimate", "description", "is_encrypted", "view_def"}),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.columns`).WillReturnRows(
			sqlmock.NewRows([]string{"schema_name", "table_name", "ordinal_pos", "column_name", "data_type", "max_length", "precision", "scale", "is_nullable", "is_pk", "default_expr", "description"}),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.check_constraints`).WillReturnRows(
			sqlmock.NewRows([]string{"schema_name", "table_name", "column_name", "constraint_name", "definition"}),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.foreign_keys`).WillReturnRows(
			sqlmock.NewRows([]string{"constraint_name", "src_schema", "src_table", "src_column", "dst_schema", "dst_table", "dst_column"}),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.sql_modules`).WillReturnRows(
			sqlmock.NewRows([]string{"schema_name", "name", "type_code", "definition", "description", "parent_schema", "parent_table", "is_instead_of", "has_ins", "has_upd", "has_del"}).
				AddRow("dbo", "sp_Cierre", "P",
					"CREATE PROCEDURE dbo.sp_Cierre AS SELECT * FROM [SRV_FIN].[Contabilidad].[dbo].[Asientos]",
					"", "", "", false, 0, 0, 0),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.parameters`).WillReturnRows(
			sqlmock.NewRows([]string{"schema_name", "routine_name", "param_name", "data_type", "max_length", "precision", "scale", "is_output"}),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.synonyms`).WillReturnRows(
			sqlmock.NewRows([]string{"schema_name", "name", "base_object_name"}),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.database_principals`).WillReturnRows(
			sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "sid_hex"}),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.database_role_members`).WillReturnRows(
			sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}),
		)
		mock.ExpectQuery(prefix + `.*FROM sys\.database_permissions`).WillReturnRows(
			sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}),
		)
	}

	dbA, mockA, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer dbA.Close()
	dbB, mockB, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer dbB.Close()

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		if dbName == "DB_A" {
			return dbA, nil
		}
		return dbB, nil
	})
	cfg := scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.10", AuthMode: storage.AuthSQL, Username: "tejonmap_ro"}

	expectDBScan(mockA)
	snapA, err := s.ScanDatabase(context.Background(), cfg, "DB_A")
	if err != nil {
		t.Fatalf("ScanDatabase(DB_A) failed: %v", err)
	}

	expectDBScan(mockB)
	snapB, err := s.ScanDatabase(context.Background(), cfg, "DB_B")
	if err != nil {
		t.Fatalf("ScanDatabase(DB_B) failed: %v", err)
	}

	if len(snapA.CodeReferences) != 1 || len(snapB.CodeReferences) != 1 {
		t.Fatalf("expected 1 code reference per DB, got %d and %d", len(snapA.CodeReferences), len(snapB.CodeReferences))
	}
	if snapA.CodeReferences[0].SourceDatabaseID != "" || snapB.CodeReferences[0].SourceDatabaseID != "" {
		t.Fatalf("expected empty SourceDatabaseID for ReplaceDatabaseSnapshot assignment")
	}
	if snapA.CodeReferences[0].ID == snapB.CodeReferences[0].ID {
		t.Fatalf("expected distinct CodeReferenceRecord.ID across DB_A and DB_B, got identical %q", snapA.CodeReferences[0].ID)
	}
	if err := mockA.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet mockA expectations: %v", err)
	}
	if err := mockB.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet mockB expectations: %v", err)
	}
}

func TestNullableCatalogColumnsAndOrphanFKsAndParamErr(t *testing.T) {
	// Verify nullable catalog columns in queries.go are wrapped with ISNULL.
	for _, needle := range []string{
		"ISNULL(d.state_desc, '')",
		"ISNULL(d.recovery_model_desc, '')",
		"ISNULL(sp.type_desc, '')",
		"ISNULL(sp.is_disabled, 0)",
		"ISNULL(sp.class_desc, '')",
		"ISNULL(sp.permission_name, '')",
		"ISNULL(sp.state_desc, '')",
		"ISNULL(c.is_nullable, 1)",
		"ISNULL(j.enabled, 0)",
		"ISNULL(dp.type_desc, '')",
		"ISNULL(dp.class_desc, '')",
		"ISNULL(dp.permission_name, '')",
		"ISNULL(dp.state_desc, '')",
	} {
		allJoined := ""
		for _, q := range allCatalogQueries() {
			allJoined += q + "\n"
		}
		if !strings.Contains(allJoined, needle) {
			t.Fatalf("expected mssql/queries.go to wrap nullable column with %q", needle)
		}
	}

	const prefix = `^SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED; SET LOCK_TIMEOUT 2000; SET DEADLOCK_PRIORITY LOW; `

	// 1. ScanServerMeta handles empty/defaulted nullable values cleanly.
	metaDB, metaMock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer metaDB.Close()

	metaMock.ExpectQuery(`FROM sys\.databases`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
			AddRow("NullMetaDB", "", false, "", "", 0.0, 0, "", "", false),
	)
	metaMock.ExpectQuery(`FROM sys\.server_principals`).WillReturnRows(
		sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "is_disabled", "is_sysadmin", "sid_hex"}).
			AddRow(10, "svc", "", false, false, ""),
	)
	metaMock.ExpectQuery(`FROM sys\.server_role_members`).WillReturnRows(
		sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}),
	)
	metaMock.ExpectQuery(`FROM sys\.server_permissions`).WillReturnRows(
		sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}).
			AddRow(10, "", "", "", ""),
	)
	metaMock.ExpectQuery(`FROM sys\.servers`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "product", "provider", "data_source", "catalog", "is_data_access_enabled", "is_rpc_out_enabled"}).
			AddRow("LS_NULL", "", "", "", "", false, false),
	)
	metaMock.ExpectQuery(`FROM sys\.dm_exec_sessions`).WillReturnRows(
		sqlmock.NewRows([]string{"database_name", "login_name", "client_host", "client_ip", "app_name", "session_count"}),
	)
	metaMock.ExpectQuery(`FROM msdb\.dbo\.sysjobsteps`).WillReturnRows(
		sqlmock.NewRows([]string{"job_id", "job_name", "enabled", "step_id", "step_name", "subsystem", "database_name", "command"}).
			AddRow("job-1", "Nightly", false, 1, "Step1", "", "", ""),
	)

	sMeta := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return metaDB, nil
	})
	meta, err := sMeta.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-null", Host: "10.0.0.10"})
	if err != nil {
		t.Fatalf("ScanServerMeta with nullable columns failed: %v", err)
	}
	if len(meta.Databases) != 1 || len(meta.Principals) != 1 || len(meta.Permissions) != 1 {
		t.Fatalf("unexpected ScanServerMeta counts: %+v", meta)
	}

	// 2. ScanDatabase skips orphan columns & orphan FKs with warnings, and reports pRows.Err().
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(prefix + `.*FROM sys\.objects`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "type_code", "row_estimate", "description", "is_encrypted", "view_def"}).
			AddRow("dbo", "Orders", "U", int64(10), "", false, ""),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.columns`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "ordinal_pos", "column_name", "data_type", "max_length", "precision", "scale", "is_nullable", "is_pk", "default_expr", "description"}).
			AddRow("dbo", "Orders", 1, "Id", "int", 4, 10, 0, true, true, "", "").
			AddRow("dbo", "MissingParent", 1, "GhostCol", "int", 4, 10, 0, true, false, "", ""),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.check_constraints`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "column_name", "constraint_name", "definition"}),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.foreign_keys`).WillReturnRows(
		sqlmock.NewRows([]string{"constraint_name", "src_schema", "src_table", "src_column", "dst_schema", "dst_table", "dst_column"}).
			AddRow("FK_Orders_Missing", "dbo", "Orders", "CustId", "dbo", "MissingTarget", "Id"),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.sql_modules`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "type_code", "definition", "description", "parent_schema", "parent_table", "is_instead_of", "has_ins", "has_upd", "has_del"}),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.parameters`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "routine_name", "param_name", "data_type", "max_length", "precision", "scale", "is_output"}).
			AddRow("dbo", "sp_Test", "@p", "int", 4, 10, 0, false).
			RowError(0, errors.New("param stream error")),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.synonyms`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "base_object_name"}),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.database_principals`).WillReturnRows(
		sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "sid_hex"}),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.database_role_members`).WillReturnRows(
		sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}),
	)
	mock.ExpectQuery(prefix + `.*FROM sys\.database_permissions`).WillReturnRows(
		sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}),
	)

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return db, nil
	})
	snap, err := s.ScanDatabase(context.Background(), scanner.ServerConfig{ID: "srv-null", Host: "10.0.0.10"}, "ERP")
	if err != nil {
		t.Fatalf("ScanDatabase failed: %v", err)
	}
	if len(snap.Columns) != 1 {
		t.Fatalf("expected orphan column skipped leaving 1 column, got %d", len(snap.Columns))
	}
	if len(snap.ForeignKeys) != 0 {
		t.Fatalf("expected orphan FK skipped leaving 0 FKs, got %d", len(snap.ForeignKeys))
	}
	joinedW := strings.Join(snap.Warnings, "\n")
	if !strings.Contains(joinedW, "GhostCol") || !strings.Contains(joinedW, "FK_Orders_Missing") || !strings.Contains(joinedW, "param stream error") {
		t.Fatalf("expected warnings for orphan column, orphan FK, and pRows.Err(), got: %v", snap.Warnings)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestMSSQLPermissionDeduplication(t *testing.T) {
	prefix := `^SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED;`

	// 1. Server permissions: distinct endpoints remain separate, exact duplicate rows are deduplicated.
	srvDB, srvMock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer srvDB.Close()

	srvMock.ExpectQuery(prefix + `.*FROM sys\.databases`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
			AddRow("master", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 4.0, 160, "SIMPLE", "MULTI_USER", false),
	)
	srvMock.ExpectQuery(prefix + `.*FROM sys\.server_principals`).WillReturnRows(
		sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "is_disabled", "is_sysadmin", "sid_hex"}).
			AddRow(2, "public", "SERVER_ROLE", false, false, ""),
	)
	srvMock.ExpectQuery(prefix + `.*FROM sys\.server_role_members`).WillReturnRows(
		sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}),
	)
	srvMock.ExpectQuery(prefix + `.*FROM sys\.server_permissions`).WillReturnRows(
		sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}).
			AddRow(2, "ENDPOINT", "TSQL Local Machine", "CONNECT", "GRANT").
			AddRow(2, "ENDPOINT", "TSQL Default TCP", "CONNECT", "GRANT").
			AddRow(2, "ENDPOINT", "TSQL Default TCP", "CONNECT", "GRANT"),
	)
	srvMock.ExpectQuery(prefix + `.*FROM sys\.servers`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "product", "provider", "data_source", "catalog", "is_data_access_enabled", "is_rpc_out_enabled"}),
	)
	srvMock.ExpectQuery(prefix + `.*FROM sys\.dm_exec_sessions`).WillReturnRows(
		sqlmock.NewRows([]string{"database_name", "login_name", "client_host", "client_ip", "app_name", "session_count"}),
	)
	srvMock.ExpectQuery(prefix + `.*FROM msdb\.dbo\.sysjobsteps`).WillReturnRows(
		sqlmock.NewRows([]string{"job_id", "job_name", "enabled", "step_id", "step_name", "subsystem", "database_name", "command"}),
	)

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return srvDB, nil
	})
	meta, err := s.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-dedup", Host: "localhost"})
	if err != nil {
		t.Fatalf("ScanServerMeta failed: %v", err)
	}
	if len(meta.Permissions) != 2 {
		t.Fatalf("expected 2 distinct server permissions after dedup, got %d: %+v", len(meta.Permissions), meta.Permissions)
	}
	if meta.Permissions[0].ID == meta.Permissions[1].ID {
		t.Fatalf("expected distinct IDs for distinct endpoints, got identical %q", meta.Permissions[0].ID)
	}
	if err := srvMock.ExpectationsWereMet(); err != nil {
		t.Fatalf("server mock unmet expectations: %v", err)
	}

	// 2. Database permissions: duplicate column-level or multi-grantor rows on same tuple deduplicate cleanly.
	dbConn, dbMock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New db: %v", err)
	}
	defer dbConn.Close()

	dbMock.ExpectQuery(prefix + `.*FROM sys\.objects`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "type_code", "row_estimate", "description", "is_encrypted", "view_def"}),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.columns`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "ordinal_pos", "column_name", "data_type", "max_length", "precision", "scale", "is_nullable", "is_pk", "default_expr", "description"}),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.check_constraints`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "column_name", "constraint_name", "definition"}),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.foreign_keys`).WillReturnRows(
		sqlmock.NewRows([]string{"constraint_name", "src_schema", "src_table", "src_column", "dst_schema", "dst_table", "dst_column"}),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.sql_modules`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "type_code", "definition", "description", "parent_schema", "parent_table", "is_instead_of", "has_ins", "has_upd", "has_del"}),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.parameters`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "routine_name", "param_name", "data_type", "max_length", "precision", "scale", "is_output"}),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.synonyms`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "name", "base_object_name"}),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.database_principals`).WillReturnRows(
		sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "sid_hex"}).
			AddRow(5, "app_reader", "SQL_USER", "0x05"),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.database_role_members`).WillReturnRows(
		sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}),
	)
	dbMock.ExpectQuery(prefix + `.*FROM sys\.database_permissions`).WillReturnRows(
		sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}).
			AddRow(5, "OBJECT_OR_COLUMN", "dbo.Orders", "SELECT", "GRANT").
			AddRow(5, "OBJECT_OR_COLUMN", "dbo.Orders", "SELECT", "GRANT"),
	)

	s2 := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return dbConn, nil
	})
	snap, err := s2.ScanDatabase(context.Background(), scanner.ServerConfig{ID: "srv-dedup", Host: "localhost"}, "ERP")
	if err != nil {
		t.Fatalf("ScanDatabase failed: %v", err)
	}
	if len(snap.Permissions) != 1 {
		t.Fatalf("expected 1 deduplicated DB permission, got %d", len(snap.Permissions))
	}
	if err := dbMock.ExpectationsWereMet(); err != nil {
		t.Fatalf("db mock unmet expectations: %v", err)
	}
}

func TestQueryDBForeignKeysExcludesMicrosoftShippedObjects(t *testing.T) {
	for _, needle := range []string{
		"fk.is_ms_shipped = 0",
		"so.is_ms_shipped = 0",
		"dto.is_ms_shipped = 0",
	} {
		if !strings.Contains(queryDBForeignKeys, needle) {
			t.Fatalf("queryDBForeignKeys must contain %q to skip internal system FKs (e.g. msdb)", needle)
		}
	}
}

func TestExecuteReadOnlyQueryFirewallAndRowCap(t *testing.T) {
	openCalled := false
	guarded := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		openCalled = true
		return nil, nil
	})
	for _, badSQL := range []string{
		"DELETE FROM dbo.Orders",
		"EXEC dbo.sp_CloseOrder",
		"SELECT 1; DROP TABLE dbo.Orders",
	} {
		if _, err := guarded.ExecuteReadOnlyQuery(context.Background(), scanner.ServerConfig{DefaultDB: "ERP"}, "ERP", badSQL, 10); err == nil {
			t.Fatalf("expected RO firewall to reject %q", badSQL)
		}
	}
	if openCalled {
		t.Fatal("expected opener NOT to be called when RO firewall rejects query")
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(`^SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED;` + `.*SELECT id, name FROM dbo\.Orders`).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "name"}).
				AddRow(1, "alpha").
				AddRow(2, []byte("beta")).
				AddRow(3, "gamma"),
		)
	mock.ExpectRollback()

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		if dbName != "ERP" {
			t.Fatalf("expected dbName ERP, got %q", dbName)
		}
		return db, nil
	})
	res, err := s.ExecuteReadOnlyQuery(context.Background(), scanner.ServerConfig{DefaultDB: "master"}, "ERP", "SELECT id, name FROM dbo.Orders", 2)
	if err != nil {
		t.Fatalf("ExecuteReadOnlyQuery valid select failed: %v", err)
	}
	if res.RowCount != 2 || !res.Truncated || res.MaxRows != 2 || len(res.Columns) != 2 {
		t.Fatalf("unexpected bounded result: %+v", res)
	}
	if res.Rows[1][1] != "beta" {
		t.Fatalf("expected Normalized cell string 'beta', got %#v", res.Rows[1][1])
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("mock unmet expectations: %v", err)
	}
}

func TestStreamReadOnlyQueryBlocksWritesAndStreamsAllRows(t *testing.T) {
	openCalled := false
	guarded := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		openCalled = true
		return nil, nil
	})
	if _, _, err := guarded.StreamReadOnlyQuery(
		context.Background(),
		scanner.ServerConfig{DefaultDB: "ERP"},
		"ERP",
		"DELETE FROM dbo.Orders",
		nil,
		nil,
	); err == nil || openCalled {
		t.Fatalf("expected RO firewall to reject DELETE before open, openCalled=%v err=%v", openCalled, err)
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	rows := sqlmock.NewRows([]string{"id", "label"})
	for i := 1; i <= 650; i++ {
		rows.AddRow(i, []byte("item"))
	}
	mock.ExpectBegin()
	mock.ExpectQuery(`^SET TRANSACTION ISOLATION LEVEL READ UNCOMMITTED;` + `.*SELECT id, label FROM dbo\.BigTable`).WillReturnRows(rows)
	mock.ExpectRollback()

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return db, nil
	})
	var gotCols []string
	var streamed int64
	dbUsed, rowCount, err := s.StreamReadOnlyQuery(
		context.Background(),
		scanner.ServerConfig{DefaultDB: "master"},
		"ERP",
		"SELECT id, label FROM dbo.BigTable",
		func(cols []string) error {
			gotCols = cols
			return nil
		},
		func(row []any) error {
			streamed++
			return nil
		},
	)
	if err != nil {
		t.Fatalf("StreamReadOnlyQuery failed: %v", err)
	}
	if dbUsed != "ERP" || rowCount != 650 || streamed != 650 || len(gotCols) != 2 {
		t.Fatalf("expected 650 streamed rows, got db=%q rowCount=%d streamed=%d cols=%v", dbUsed, rowCount, streamed, gotCols)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("mock unmet expectations: %v", err)
	}
}

func TestMSSQLROScriptCommentSanitizationWindowsLoginAndAuditedAt(t *testing.T) {
	s := New()
	script := s.GenerateReadOnlyScript(
		scanner.ServerConfig{AuthMode: storage.AuthWindowsSSPI, DefaultDB: "ERP"},
		scanner.AuditReport{
			Status:        storage.AuditAmber,
			EngineVersion: "16.0.1000.6\nDROP TABLE dbo.Hack;--",
			Issues: []scanner.AuditIssue{
				{Code: "EXCESSIVE", Severity: "amber", Message: "Msg\r\nEXEC evil", Detail: "Det\nGO"},
			},
		},
	)
	if !strings.Contains(script, `CREATE LOGIN [DOMINIO\usuario_ro] FROM WINDOWS;`) {
		t.Fatalf("expected Windows domain placeholder in RO script, got:\n%s", script)
	}
	for _, line := range strings.Split(script, "\n") {
		if strings.HasPrefix(line, "--") {
			if strings.Contains(line, "DROP TABLE") || strings.Contains(line, "EXEC evil") {
				// They should remain inside the single '--' comment line, never split onto an uncommented executable line.
			}
		} else if strings.Contains(line, "DROP TABLE") || strings.Contains(line, "EXEC evil") || strings.TrimSpace(line) == "GO" {
			t.Fatalf("newline in comment data injected uncommented SQL line %q in:\n%s", line, script)
		}
	}

	// Verify TestAndAudit detects ALTER ANY LOGIN / ALTER ANY DATABASE / IMPERSONATE ANY LOGIN and class-1 object write + sets AuditedAt.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	sc := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) { return db, nil })
	mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).AddRow("16.0.1000.6", "Standard", "ro"),
	)
	mock.ExpectQuery(`IS_SRVROLEMEMBER`).WillReturnRows(
		sqlmock.NewRows([]string{
			"sysadmin", "serveradmin", "securityadmin", "dbcreator", "bulkadmin",
			"view_server_state", "view_any_definition", "control_server",
			"alter_any_login", "alter_any_database", "impersonate_any_login", "extra_elevated",
		}).AddRow(0, 0, 0, 0, 0, 1, 1, 0, 1, 0, 0, ""),
	)
	mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
		sqlmock.NewRows([]string{
			"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin",
			"view_def", "can_insert", "can_update", "can_delete", "can_alter",
			"has_control_db", "has_schema_write", "has_object_write",
		}).AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1),
	)
	rep, err := sc.TestAndAudit(context.Background(), scanner.ServerConfig{Host: "sql", DefaultDB: "ERP", Username: "ro"})
	if err != nil {
		t.Fatalf("TestAndAudit failed: %v", err)
	}
	if rep.Status != storage.AuditAmber {
		t.Fatalf("expected AuditAmber for ALTER ANY LOGIN + object write, got %q", rep.Status)
	}
	if _, err := time.Parse(time.RFC3339, rep.AuditedAt); err != nil {
		t.Fatalf("expected RFC3339 AuditedAt, got %q (%v)", rep.AuditedAt, err)
	}

	// Verify msdb denial sets JobStepsFailed without setting LinksFailed, and CHECK failure sets ConstraintsFailed.
	dbMeta, mockMeta, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer dbMeta.Close()
	mockMeta.ExpectQuery(`FROM sys\.databases`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
			AddRow("ERP", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 10.0, 130, "FULL", "MULTI_USER", false),
	)
	mockMeta.ExpectQuery(`FROM sys\.server_principals`).WillReturnRows(sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "is_disabled", "is_sysadmin", "sid_hex"}))
	mockMeta.ExpectQuery(`FROM sys\.server_role_members`).WillReturnRows(sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}))
	mockMeta.ExpectQuery(`FROM sys\.server_permissions`).WillReturnRows(sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}))
	mockMeta.ExpectQuery(`FROM sys\.servers`).WillReturnRows(sqlmock.NewRows([]string{"name", "product", "provider", "data_source", "catalog", "is_data_access_enabled", "is_rpc_out_enabled"}))
	mockMeta.ExpectQuery(`FROM sys\.dm_exec_sessions`).WillReturnRows(sqlmock.NewRows([]string{"database_name", "login_name", "client_host", "client_ip", "app_name", "session_count"}))
	mockMeta.ExpectQuery(`FROM msdb\.dbo\.sysjobsteps`).WillReturnError(errors.New("SELECT permission denied on sysjobs"))
	scMeta := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) { return dbMeta, nil })
	meta, err := scMeta.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-msdb", Host: "sql"})
	if err != nil {
		t.Fatalf("ScanServerMeta: %v", err)
	}
	if !meta.JobStepsFailed || meta.LinksFailed {
		t.Fatalf("expected JobStepsFailed=true and LinksFailed=false on msdb denial, got %+v", meta)
	}
}

func TestExecuteReadOnlyQueryColumnTypes(t *testing.T) {
	if got := formatSQLColumnType(nil); got != "" {
		t.Fatalf("expected empty type for nil ColumnType, got %q", got)
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	rows := mock.NewRowsWithColumnDefinition(
		mock.NewColumn("id").OfType("INT", int64(1)),
		mock.NewColumn("nombre").OfType("NVARCHAR", "alpha").WithLength(120),
		mock.NewColumn("total").OfType("DECIMAL", "12.50").WithPrecisionAndScale(18, 2),
		mock.NewColumn("detalle").OfType("VARCHAR", "texto").WithLength(2147483647),
	).AddRow(1, "alpha", "12.50", "texto")

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT id, nombre, total, detalle FROM dbo\.Items`).WillReturnRows(rows)
	mock.ExpectRollback()

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return db, nil
	})
	res, err := s.ExecuteReadOnlyQuery(context.Background(), scanner.ServerConfig{DefaultDB: "ERP"}, "ERP", "SELECT id, nombre, total, detalle FROM dbo.Items", 10)
	if err != nil {
		t.Fatalf("ExecuteReadOnlyQuery failed: %v", err)
	}
	want := []string{"int", "nvarchar(120)", "decimal(18,2)", "varchar(max)"}
	if !reflect.DeepEqual(res.ColumnTypes, want) {
		t.Fatalf("expected ColumnTypes %v, got %v", want, res.ColumnTypes)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("mock unmet expectations: %v", err)
	}
}

func TestLowImpactDefaultsAndSingleSessionAuditScan(t *testing.T) {
	if maxOpenConns != 1 {
		t.Fatalf("expected maxOpenConns=1 for minimal DB impact, got %d", maxOpenConns)
	}
	for name, q := range allCatalogQueries() {
		if strings.Contains(q, "\nFROM ") && !strings.Contains(q, "OPTION (MAXDOP 1)") {
			t.Fatalf("expected FROM query %q to include OPTION (MAXDOP 1)", name)
		}
	}

	// 1. Unchanged fingerprint skips all heavy catalog queries in a single session.
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
			AddRow("15.0.2000.5", "Standard", "tejonmap_ro"),
	)
	mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
			AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0),
	)
	mock.ExpectQuery(`MAX\(o\.modify_date\)`).WillReturnRows(
		sqlmock.NewRows([]string{"object_count", "max_modify_date"}).
			AddRow(42, "2026-12-09T10:00:00"),
	)
	// D16: unchanged DB still refreshes principals, memberships, and permissions.
	mock.ExpectQuery(`FROM sys\.database_principals`).WillReturnRows(
		sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "sid_hex"}).
			AddRow(5, "app_user", "SQL_USER", "0x05"),
	)
	mock.ExpectQuery(`FROM sys\.database_role_members`).WillReturnRows(
		sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}),
	)
	mock.ExpectQuery(`FROM sys\.database_permissions`).WillReturnRows(
		sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}).
			AddRow(5, "COLUMN", "dbo.Personas.rut", "SELECT", "DENY"),
	)
	mock.ExpectQuery(`JOIN sys\.allocation_units`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "data_mb", "index_mb", "lob_mb", "total_mb"}).
			AddRow("dbo", "Personas", 10.0, 2.0, 0.0, 12.5),
	)
	mock.ExpectQuery(`FROM sys\.database_files`).WillReturnRows(
		sqlmock.NewRows([]string{"alloc_data_mb", "used_data_mb", "log_mb"}).
			AddRow(20.0, 12.0, 8.0),
	)

	openCount := 0
	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		openCount++
		return db, nil
	})
	rep, snap, err := s.AuditAndScanDatabase(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.1"}, "CoreERP", scanner.ScanDatabaseOptions{
		SkipIfUnchanged:     true,
		PreviousFingerprint: "v2:42:2026-12-09T10:00:00",
	})
	if err != nil {
		t.Fatalf("AuditAndScanDatabase unchanged: %v", err)
	}
	if openCount != 1 {
		t.Fatalf("expected exactly 1 connection open, got %d", openCount)
	}
	if rep.Status != storage.AuditGreen || !snap.Unchanged || snap.SchemaFingerprint != "v2:42:2026-12-09T10:00:00" {
		t.Fatalf("unexpected unchanged result: status=%q snap=%+v", rep.Status, snap)
	}
	if len(snap.Principals) != 1 || snap.Principals[0].MetadataJSON != `{"sid":"0x05"}` || len(snap.Permissions) != 1 || snap.Permissions[0].ScopeType != "COLUMN" || snap.Permissions[0].ObjectName != "dbo.Personas.rut" {
		t.Fatalf("expected unchanged DB to still refresh security with SID and column perm, got principals=%+v perms=%+v", snap.Principals, snap.Permissions)
	}
	if snap.DatabaseSizeMB != 28 || snap.DatabaseStorage == nil || snap.DatabaseStorage.DataMB != 10 || snap.DatabaseStorage.IndexMB != 2 || snap.DatabaseStorage.DataFreeMB != 8 || snap.DatabaseStorage.LogMB != 8 || len(snap.ObjectStorageUpdates) != 1 {
		t.Fatalf("expected unchanged DB to refresh storage sizing, got size=%v storage=%+v objs=%+v", snap.DatabaseSizeMB, snap.DatabaseStorage, snap.ObjectStorageUpdates)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}

	// 2. AMBER without AllowAmber aborts before fingerprint or catalog queries.
	dbAmber, mockAmber, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New amber: %v", err)
	}
	defer dbAmber.Close()
	mockAmber.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
			AddRow("15.0.2000.5", "Standard", "writer_login"),
	)
	mockAmber.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
			AddRow(0, 1, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0),
	)
	sAmber := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return dbAmber, nil
	})
	repAmber, snapAmber, err := sAmber.AuditAndScanDatabase(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.1"}, "CoreERP", scanner.ScanDatabaseOptions{
		AllowAmber: false,
	})
	if err != nil {
		t.Fatalf("AuditAndScanDatabase amber: %v", err)
	}
	if repAmber.Status != storage.AuditAmber || snapAmber.Unchanged || len(snapAmber.Objects) != 0 {
		t.Fatalf("expected AMBER short-circuit, got status=%q snap=%+v", repAmber.Status, snapAmber)
	}
	if err := mockAmber.ExpectationsWereMet(); err != nil {
		t.Fatalf("amber unmet expectations: %v", err)
	}
}

func TestBuildDSNDefaultDialTimeoutAndPauseClosesIdleConnections(t *testing.T) {
	dsn, err := BuildDSN(scanner.ServerConfig{
		Host:     "sql-timeout.corp.local",
		AuthMode: storage.AuthSQL,
		Username: "tejonmap_ro",
		Password: "pw",
	})
	if err != nil {
		t.Fatalf("BuildDSN: %v", err)
	}
	if !strings.Contains(dsn, "dial timeout=15") {
		t.Fatalf("expected default dial timeout=15 in DSN %q", dsn)
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
			AddRow("15.0.2000.5", "Standard", "tejonmap_ro"),
	)
	mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
			AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0),
	)

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return db, nil
	})
	var idleBeforePause, idleWhilePaused int
	hookCalled := false
	_, _, err = s.AuditAndScanDatabase(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.1"}, "CoreERP", scanner.ScanDatabaseOptions{
		WaitIfPausedWithHook: func(ctx context.Context, onPaused func()) error {
			hookCalled = true
			idleBeforePause = db.Stats().Idle
			if onPaused != nil {
				onPaused()
			}
			idleWhilePaused = db.Stats().Idle
			return context.Canceled
		},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled after pause hook, got %v", err)
	}
	if !hookCalled {
		t.Fatal("expected WaitIfPausedWithHook to be called")
	}
	if idleBeforePause != 1 {
		t.Fatalf("expected 1 idle MSSQL connection before onPaused, got %d", idleBeforePause)
	}
	if idleWhilePaused != 0 {
		t.Fatalf("expected 0 idle MSSQL connections while paused, got %d", idleWhilePaused)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}

func TestAuditFlagsExtraElevatedServerRights(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return db, nil
	})

	mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
			AddRow("16.0.1000.6", "Standard", "ops_login"),
	)
	mock.ExpectQuery(`IS_SRVROLEMEMBER`).WillReturnRows(
		sqlmock.NewRows([]string{"sysadmin", "serveradmin", "securityadmin", "dbcreator", "bulkadmin", "view_server_state", "view_any_definition", "control_server", "alter_any_login", "alter_any_database", "impersonate_any_login", "extra_elevated"}).
			AddRow(0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, "processadmin,SHUTDOWN,"),
	)
	mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
			AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0),
	)

	report, err := s.TestAndAudit(context.Background(), scanner.ServerConfig{
		Host: "sql-2022", DefaultDB: "ERP", AuthMode: storage.AuthSQL, Username: "ops_login",
	})
	if err != nil {
		t.Fatalf("TestAndAudit failed: %v", err)
	}
	if report.Status != storage.AuditAmber {
		t.Fatalf("expected amber for processadmin + SHUTDOWN, got %q (issues=%+v)", report.Status, report.Issues)
	}
	found := map[string]string{}
	for _, issue := range report.Issues {
		for _, name := range []string{"processadmin", "SHUTDOWN"} {
			if strings.Contains(issue.Message, name) {
				found[name] = issue.Code
			}
		}
	}
	if found["processadmin"] != "EXCESSIVE_SERVER_ROLE" || found["SHUTDOWN"] != "EXCESSIVE_SERVER_PERMISSION" {
		t.Fatalf("expected role and permission issues, got %v (issues=%+v)", found, report.Issues)
	}
}

func TestScanServerMetaCapturesRoutineAndJobActivity(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	mock.ExpectQuery(`FROM sys\.databases`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
			AddRow("DWH", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 10.0, 130, "FULL", "MULTI_USER", false),
	)
	mock.ExpectQuery(`FROM sys\.server_principals`).WillReturnRows(sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "is_disabled", "is_sysadmin", "sid_hex"}))
	mock.ExpectQuery(`FROM sys\.server_role_members`).WillReturnRows(sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}))
	mock.ExpectQuery(`FROM sys\.server_permissions`).WillReturnRows(sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}))
	mock.ExpectQuery(`FROM sys\.servers`).WillReturnRows(sqlmock.NewRows([]string{"name", "product", "provider", "data_source", "catalog", "is_data_access_enabled", "is_rpc_out_enabled"}))
	mock.ExpectQuery(`FROM sys\.dm_exec_sessions`).WillReturnRows(sqlmock.NewRows([]string{"database_name", "login_name", "client_host", "client_ip", "app_name", "session_count"}))
	mock.ExpectQuery(`FROM msdb\.dbo\.sysjobsteps`).WillReturnRows(sqlmock.NewRows([]string{"job_id", "job_name", "enabled", "step_id", "step_name", "subsystem", "database_name", "command"}))
	mock.ExpectQuery(`FROM sys\.dm_exec_procedure_stats`).WillReturnRows(
		sqlmock.NewRows([]string{"database_name", "schema_name", "routine_name", "run_count", "window_seconds", "last_run_at"}).
			AddRow("DWH", "dbo", "usp_CargaSabana", int64(48), int64(172800), "2026-12-10 03:00:05").
			AddRow("", "", "", int64(9), int64(60), ""),
	)
	mock.ExpectQuery(`FROM msdb\.dbo\.sysjobs j`).WillReturnRows(
		sqlmock.NewRows([]string{"job_id", "job_name", "enabled", "run_count", "fail_count", "window_seconds", "last_run_at", "last_failed_at", "last_status", "failed_step", "last_error"}).
			AddRow("J1", "Carga nocturna", true, int64(30), int64(2), int64(2592000), "2026-12-10 03:00:00", "2026-12-09 03:00:00", 0, "Paso 1", "Timeout expired").
			AddRow("J2", "Nunca corrio", false, int64(0), int64(0), int64(0), "", "", -1, "", ""),
	)
	mock.ExpectQuery(`JOIN sys\.master_files`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "data_mb", "log_mb"}).
			AddRow("DWH", 8.0, 2.0),
	)

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) { return db, nil })
	meta, err := s.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.10", AuthMode: storage.AuthSQL, Username: "tejonmap_ro"})
	if err != nil {
		t.Fatalf("ScanServerMeta: %v", err)
	}
	if len(meta.Warnings) != 0 {
		t.Fatalf("expected no warnings, got %v", meta.Warnings)
	}
	if len(meta.ActivityKinds) != 2 || len(meta.Activity) != 3 {
		t.Fatalf("expected routine+job kinds and 3 rows (unnamed routine dropped), got kinds=%v rows=%d", meta.ActivityKinds, len(meta.Activity))
	}
	rt, job, idle := meta.Activity[0], meta.Activity[1], meta.Activity[2]
	if rt.Kind != "routine" || rt.Name != "usp_CargaSabana" || rt.RunCount != 48 || rt.WindowSeconds != 172800 {
		t.Fatalf("unexpected routine stat: %+v", rt)
	}
	if job.Kind != "job" || job.FailCount != 2 || job.LastStatus != "failed" || job.LastError != "Paso 1: Timeout expired" || !job.Enabled {
		t.Fatalf("unexpected job stat: %+v", job)
	}
	if idle.LastStatus != "" || idle.Enabled || idle.RunCount != 0 {
		t.Fatalf("unexpected never-run job stat: %+v", idle)
	}
}

func TestScanServerMetaSkipsSingleUserAndAllowsAutoCloseF3(t *testing.T) {
	// F3: Verify queryDatabases checks SINGLE_USER BEFORE calling HAS_DBACCESS,
	// and does NOT skip AUTO_CLOSE databases by default (SQL Server Express default).
	idxSingle := strings.Index(queryDatabases, "SINGLE_USER")
	idxHas := strings.Index(queryDatabases, "HAS_DBACCESS")
	if idxSingle < 0 || idxHas < 0 || idxSingle > idxHas {
		t.Fatalf("queryDatabases must check SINGLE_USER before HAS_DBACCESS:\n%s", queryDatabases)
	}
	if strings.Contains(queryDatabases, "WHEN ISNULL(d.is_auto_close_on, 0) = 1 THEN 0") {
		t.Fatalf("queryDatabases must not mark AUTO_CLOSE databases inaccessible by default:\n%s", queryDatabases)
	}

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`FROM sys\.databases`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "state_desc", "accessible", "owner", "collation", "size_mb", "compatibility_level", "recovery_model_desc", "user_access_desc", "is_auto_close_on"}).
			AddRow("ERP", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 100.0, 150, "FULL", "MULTI_USER", false).
			AddRow("Maint_Single", "ONLINE", false, "sa", "SQL_Latin1_General_CP1_CI_AS", 20.0, 150, "SIMPLE", "SINGLE_USER", false).
			AddRow("Express_AutoClose", "ONLINE", true, "sa", "SQL_Latin1_General_CP1_CI_AS", 15.0, 160, "SIMPLE", "MULTI_USER", true),
	)
	mock.ExpectQuery(`FROM sys\.server_principals`).WillReturnRows(sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "is_disabled", "is_sysadmin", "sid_hex"}))
	mock.ExpectQuery(`FROM sys\.server_role_members`).WillReturnRows(sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}))
	mock.ExpectQuery(`FROM sys\.server_permissions`).WillReturnRows(sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}))
	mock.ExpectQuery(`FROM sys\.servers`).WillReturnRows(sqlmock.NewRows([]string{"name", "product", "provider", "data_source", "catalog", "is_data_access_enabled", "is_rpc_out_enabled"}))
	mock.ExpectQuery(`FROM sys\.dm_exec_sessions`).WillReturnRows(sqlmock.NewRows([]string{"database_name", "login_name", "client_host", "client_ip", "app_name", "session_count"}))
	mock.ExpectQuery(`FROM msdb\.dbo\.sysjobsteps`).WillReturnRows(sqlmock.NewRows([]string{"job_id", "job_name", "enabled", "step_id", "step_name", "subsystem", "database_name", "command"}))

	s := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) { return db, nil })
	meta, err := s.ScanServerMeta(context.Background(), scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.10", AuthMode: storage.AuthSQL, Username: "tejonmap_ro"})
	if err != nil {
		t.Fatalf("ScanServerMeta: %v", err)
	}
	if len(meta.Databases) != 3 {
		t.Fatalf("expected 3 databases, got %d", len(meta.Databases))
	}
	if !meta.Databases[0].Accessible || meta.Databases[1].Accessible || !meta.Databases[2].Accessible {
		t.Fatalf("expected ERP and Express_AutoClose accessible, SINGLE_USER inaccessible: %+v", meta.Databases)
	}
	if !strings.Contains(meta.Databases[2].MetadataJSON, `"auto_close":true`) || strings.Contains(meta.Databases[2].MetadataJSON, "skip_reason") {
		t.Fatalf("unexpected AUTO_CLOSE MetadataJSON: %s", meta.Databases[2].MetadataJSON)
	}
	joined := strings.Join(meta.Warnings, "\n")
	if !strings.Contains(joined, "Maint_Single") || !strings.Contains(joined, "single_user") {
		t.Fatalf("expected SINGLE_USER skip warning, got %v", meta.Warnings)
	}
	if strings.Contains(joined, "Express_AutoClose") || strings.Contains(joined, "auto_close") {
		t.Fatalf("must NOT emit AUTO_CLOSE skip warning by default, got %v", meta.Warnings)
	}
}

func TestMSSQLStorageSizingPreservesContentHash(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(`JOIN sys\.allocation_units`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "data_mb", "index_mb", "lob_mb", "total_mb"}).
			AddRow("dbo", "Orders", 120.5, 25.25, 10.0, 160.0),
	)
	mock.ExpectQuery(`FROM sys\.database_files`).WillReturnRows(
		sqlmock.NewRows([]string{"alloc_data_mb", "used_data_mb", "log_mb"}).
			AddRow(200.0, 160.0, 48.5),
	)

	ro := scanner.WrapReadOnlyDB(db)
	origHash := "hash-orders-stable"
	snap := scanner.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "obj-1", SchemaName: "dbo", Name: "Orders", ObjectType: "table", ContentHash: origHash},
		},
	}
	sc := New()
	if err := sc.scanDBStorageSizing(context.Background(), ro, "2026-12-21T18:00:00Z", &snap); err != nil {
		t.Fatalf("scanDBStorageSizing: %v", err)
	}
	if snap.Objects[0].ContentHash != origHash {
		t.Fatalf("ContentHash mutated by sizing metadata: got %q, want %q", snap.Objects[0].ContentHash, origHash)
	}
	objInfo, ok := storage.ExtractObjectStorage(snap.Objects[0].MetadataJSON)
	if !ok || objInfo.TotalMB != 160 || objInfo.DataMB != 120.5 || objInfo.IndexMB != 25.25 || objInfo.LobMB != 10 || objInfo.DataFreeMB != 4.25 {
		t.Fatalf("unexpected ObjectStorageInfo: ok=%v info=%+v", ok, objInfo)
	}
	if snap.DatabaseSizeMB != 248.5 || snap.DatabaseStorage == nil || snap.DatabaseStorage.DataMB != 134.75 || snap.DatabaseStorage.IndexMB != 25.25 || snap.DatabaseStorage.DataFreeMB != 40 || snap.DatabaseStorage.LogMB != 48.5 {
		t.Fatalf("unexpected database sizing: size=%v storage=%+v", snap.DatabaseSizeMB, snap.DatabaseStorage)
	}
	if sum := snap.DatabaseStorage.DataMB + snap.DatabaseStorage.IndexMB + snap.DatabaseStorage.DataFreeMB + snap.DatabaseStorage.LogMB; sum != snap.DatabaseSizeMB {
		t.Fatalf("breakdown sum %v != DatabaseSizeMB %v", sum, snap.DatabaseSizeMB)
	}
	if !strings.Contains(queryDBObjectSizes, "t.type IN ('U', 'V')") {
		t.Fatalf("expected indexed views in queryDBObjectSizes: %s", queryDBObjectSizes)
	}

	// Verify server-level file breakdown enrichment.
	mock.ExpectQuery(`JOIN sys\.master_files`).WillReturnRows(
		sqlmock.NewRows([]string{"name", "data_mb", "log_mb"}).
			AddRow("ERP", 500.0, 64.0),
	)
	meta := scanner.ServerMeta{
		Databases: []scanner.DatabaseInfo{{Name: "ERP", SizeMB: 0, MetadataJSON: `{"compatibility_level":160}`}},
	}
	if err := sc.scanDatabaseFileSizes(context.Background(), ro, &meta); err != nil {
		t.Fatalf("scanDatabaseFileSizes: %v", err)
	}
	dbInfo, ok := storage.ExtractDatabaseStorage(meta.Databases[0].MetadataJSON)
	if !ok || dbInfo.DataMB != 500 || dbInfo.LogMB != 64 || meta.Databases[0].SizeMB != 564 {
		t.Fatalf("unexpected server DB file sizes: ok=%v size=%v info=%+v", ok, meta.Databases[0].SizeMB, dbInfo)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestG13MSSQLPartialObjectSizesDiscardedOnRowsErr(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()
	ro := scanner.WrapReadOnlyDBForEngine(db, storage.EngineMSSQL)
	sc := New()

	mock.ExpectQuery(`FROM sys\.objects t`).WillReturnRows(
		sqlmock.NewRows([]string{"schema_name", "table_name", "data_mb", "index_mb", "lob_mb", "total_mb"}).
			AddRow("dbo", "Orders", 100.0, 50.0, 0.0, 150.0).
			AddRow("dbo", "Cut", 20.0, 5.0, 0.0, 25.0).
			RowError(1, errors.New("connection reset mid-stream")),
	)

	_, dbSt, updates, warnings, err := sc.readDBStorageSizing(context.Background(), ro, "2026-12-24T12:00:00Z")
	if err != nil {
		t.Fatalf("readDBStorageSizing error: %v", err)
	}
	if len(updates) != 0 || dbSt != nil {
		t.Fatalf("G13 FAIL: partial object updates and DB breakdown must be discarded, got dbSt=%+v updates=%+v", dbSt, updates)
	}
	if len(warnings) == 0 || !strings.Contains(warnings[0], "mssql object sizes skipped") {
		t.Fatalf("G13 FAIL: expected warning for discarded MSSQL object sizes, got %v", warnings)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestQueryDBPermissionsAvoidsLockingMetadataFunctions(t *testing.T) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, queryDBPermissions); err != nil {
		t.Fatalf("queryDBPermissions must pass read-only guard: %v", err)
	}
	upper := strings.ToUpper(queryDBPermissions)
	for _, fn := range []string{
		"OBJECT_SCHEMA_NAME(",
		"OBJECT_NAME(",
		"COL_NAME(",
		"SCHEMA_NAME(",
		"USER_NAME(",
		"TYPE_NAME(",
	} {
		if strings.Contains(upper, fn) {
			t.Fatalf("queryDBPermissions must avoid locking metadata helper %s; got:\n%s", fn, queryDBPermissions)
		}
	}
	for _, join := range []string{
		"SYS.ALL_OBJECTS",
		"SYS.ALL_COLUMNS",
		"SYS.SCHEMAS",
		"SYS.DATABASE_PRINCIPALS",
		"SYS.TYPES",
	} {
		if !strings.Contains(upper, join) {
			t.Fatalf("queryDBPermissions should join %s; got:\n%s", join, queryDBPermissions)
		}
	}
}

func TestAuditAndScanDatabaseRetriesTransientVersionTimeoutAndPermissionsLock1222(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	defer db.Close()

	// 1st attempt of readServerVersion times out; 2nd attempt succeeds.
	mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnError(context.DeadlineExceeded)
	mock.ExpectQuery(`SERVERPROPERTY\('ProductVersion'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"product_version", "edition", "login_name"}).
			AddRow("16.0.1000.6", "Enterprise Edition", "tejonmap_ro"),
	)
	mock.ExpectQuery(`IS_MEMBER\('db_owner'\)`).WillReturnRows(
		sqlmock.NewRows([]string{"db_owner", "db_datawriter", "db_ddladmin", "db_securityadmin", "db_accessadmin", "view_def", "can_insert", "can_update", "can_delete", "can_alter", "has_control_db", "has_schema_write", "has_object_write"}).
			AddRow(0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0),
	)
	mock.ExpectQuery(`MAX\(o\.modify_date\)`).WillReturnRows(
		sqlmock.NewRows([]string{"object_count", "max_modify_date"}).
			AddRow(42, "2026-12-23T10:00:00"),
	)
	mock.ExpectQuery(`FROM sys\.database_principals`).WillReturnRows(
		sqlmock.NewRows([]string{"principal_id", "name", "type_desc", "sid_hex"}).
			AddRow(5, "app_user", "SQL_USER", "0x05"),
	)
	mock.ExpectQuery(`FROM sys\.database_role_members`).WillReturnRows(
		sqlmock.NewRows([]string{"member_principal_id", "role_principal_id"}),
	)
	// 1st attempt of queryDBPermissions hits lock timeout 1222; 2nd attempt succeeds with 1 row.
	mock.ExpectQuery(`FROM sys\.database_permissions`).WillReturnError(errors.New("mssql: Lock request time out period exceeded. (1222)"))
	mock.ExpectQuery(`FROM sys\.database_permissions`).WillReturnRows(
		sqlmock.NewRows([]string{"grantee_principal_id", "class_desc", "object_name", "permission_name", "state_desc"}).
			AddRow(5, "OBJECT_OR_COLUMN", "dbo.Facturas", "SELECT", "GRANT"),
	)

	sc := newWithOpener(func(cfg scanner.ServerConfig, dbName string) (*sql.DB, error) {
		return db, nil
	})
	sc.retryDelay = -1

	rep, snap, err := sc.AuditAndScanDatabase(
		context.Background(),
		scanner.ServerConfig{ID: "srv-1", Host: "10.0.0.1", LowImpact: true},
		"GCOV_Programacion",
		scanner.ScanDatabaseOptions{
			SkipIfUnchanged:     true,
			PreviousFingerprint: "v2:42:2026-12-23T10:00:00",
		},
	)
	if err != nil {
		t.Fatalf("AuditAndScanDatabase failed after transient errors: %v", err)
	}
	if rep.Status != storage.AuditGreen {
		t.Fatalf("expected green audit report, got %q", rep.Status)
	}
	if snap.SecurityFailed {
		t.Fatalf("expected SecurityFailed=false after lock retry, warnings=%v", snap.Warnings)
	}
	if len(snap.Permissions) != 1 || snap.Permissions[0].ObjectName != "dbo.Facturas" {
		t.Fatalf("expected exactly 1 permission without duplicates, got %+v", snap.Permissions)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
}

func TestG24MSSQLDBPermissionsIncludeSchemaAndObjectOwners(t *testing.T) {
	if err := scanner.ValidateReadOnlyQueryForEngine(storage.EngineMSSQL, queryDBPermissions); err != nil {
		t.Fatalf("queryDBPermissions must pass read-only guard: %v", err)
	}
	upper := strings.ToUpper(queryDBPermissions)
	for _, want := range []string{
		"UNION ALL",
		"S.PRINCIPAL_ID AS GRANTEE_PRINCIPAL_ID",
		"N'SCHEMA' AS CLASS_DESC",
		"S.SCHEMA_ID < 16384",
		"S.NAME NOT IN (N'SYS', N'INFORMATION_SCHEMA', N'GUEST')",
		"S.PRINCIPAL_ID NOT IN (0, 1, 2, 3, 4)",
		"O.PRINCIPAL_ID AS GRANTEE_PRINCIPAL_ID",
		"O.PRINCIPAL_ID IS NOT NULL",
		"O.PRINCIPAL_ID NOT IN (0, 1, 2, 3, 4)",
		"N'CONTROL' AS PERMISSION_NAME",
	} {
		if !strings.Contains(upper, want) {
			t.Fatalf("G24: queryDBPermissions missing %s:\n%s", want, queryDBPermissions)
		}
	}
	for _, fn := range []string{"OBJECT_SCHEMA_NAME(", "OBJECT_NAME(", "COL_NAME(", "SCHEMA_NAME(", "USER_NAME(", "TYPE_NAME("} {
		if strings.Contains(upper, fn) {
			t.Fatalf("G24: queryDBPermissions must avoid locking helper %s", fn)
		}
	}
	if strings.Count(upper, "OPTION (MAXDOP 1)") != 1 || !strings.HasSuffix(strings.TrimSpace(upper), "OPTION (MAXDOP 1)") {
		t.Fatalf("G24: queryDBPermissions must end with a single OPTION (MAXDOP 1):\n%s", queryDBPermissions)
	}
}
