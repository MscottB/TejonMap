package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
)

func sampleBaselinePayload(serverName, dbName string, rowEst int64, capturedAt string) BaselinePayload {
	return BaselinePayload{
		SchemaVersion: BaselineSchemaVersion,
		CapturedAt:    capturedAt,
		ServerName:    serverName,
		Engine:        EngineMSSQL,
		EngineVersion: "16.0.4100",
		DatabaseName:  dbName,
		Owner:         "sa",
		Collation:     "SQL_Latin1_General_CP1_CI_AS",
		SizeMB:        128.5,
		Objects: []BaselineObject{
			{
				SchemaName:  "dbo",
				Name:        "Orders",
				ObjectType:  "table",
				RowEstimate: rowEst,
				Description: "Customer orders",
				Columns: []BaselineColumn{
					{OrdinalPos: 2, Name: "CustomerID", DataType: "int", IsNullable: false},
					{OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsNullable: false, IsPK: true},
				},
			},
			{
				SchemaName: "dbo",
				Name:       "vw_ActiveOrders",
				ObjectType: "view",
				Columns: []BaselineColumn{
					{OrdinalPos: 1, Name: "OrderID", DataType: "bigint", IsNullable: false},
				},
			},
		},
		ForeignKeys: []BaselineForeignKey{
			{
				ConstraintName: "FK_Orders_Customers",
				SrcSchema:      "dbo",
				SrcTable:       "Orders",
				SrcColumn:      "CustomerID",
				DstSchema:      "dbo",
				DstTable:       "Customers",
				DstColumn:      "CustomerID",
			},
		},
		Routines: []BaselineRoutine{
			{
				SchemaName:  "dbo",
				Name:        "usp_GetOrders",
				RoutineType: "procedure",
				Signature:   "@CustomerID int",
				Definition:  "CREATE PROCEDURE dbo.usp_GetOrders AS SELECT OrderID FROM dbo.Orders;",
			},
		},
		Permissions: []BaselinePermission{
			{
				PrincipalName:  "app_reader",
				PrincipalType:  "SQL_USER",
				ScopeType:      "OBJECT",
				ObjectName:     "dbo.Orders",
				PermissionName: "SELECT",
				State:          "GRANT",
			},
		},
		RoleMemberships: []BaselineRoleMembership{
			{MemberName: "app_reader", RoleName: "db_datareader", Scope: "database"},
		},
		Annotations: []BaselineAnnotation{
			{
				TargetKind:  "database",
				TargetKey:   "srv-1/" + dbName,
				RelativeKey: dbName,
				Notes:       "Core billing database note",
				Source:      "human",
			},
		},
	}
}

func TestBaselineEncryptedRoundTripAndFilters(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	srv := ServerRecord{ID: "srv-1", Name: "PROD-SQL", Engine: EngineMSSQL, Host: "10.0.0.10", AuthMode: AuthSQL}
	if err := store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	dbRec := DatabaseRecord{ID: "db-1", ServerID: "srv-1", Name: "Sales", Accessible: true}
	if err := store.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{Databases: []DatabaseRecord{dbRec}}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	secretNote := "Pre-deploy ticket INC-998877"
	payload := sampleBaselinePayload("PROD-SQL", "Sales", 5000, "2026-12-11T15:00:00Z")
	created, err := store.CreateBaseline(ctx, BaselineRecord{
		ServerID:     "srv-1",
		DatabaseID:   "db-1",
		ServerName:   "PROD-SQL",
		Engine:       EngineMSSQL,
		DatabaseName: "Sales",
		Label:        "Pre-deploy v4.2",
		Category:     BaselineCategoryPreDeploy,
		Notes:        secretNote,
	}, payload)
	if err != nil {
		t.Fatalf("CreateBaseline: %v", err)
	}

	if created.ID == "" || len(created.SchemaHash) != 64 || len(created.ContentHash) != 64 {
		t.Fatalf("unexpected hashes/id: %+v", created)
	}
	if created.PayloadBytes <= 0 || created.Summary.Tables != 1 || created.Summary.Views != 1 || created.Summary.Columns != 3 || created.Summary.Routines != 1 || created.Summary.Permissions != 1 || created.Summary.Annotations != 1 {
		t.Fatalf("unexpected summary: %+v", created.Summary)
	}

	// Verify encryption at rest directly in SQLite.
	var rawNotes, rawPayloadEnc string
	if err := store.db.QueryRowContext(ctx, `SELECT notes, payload_enc FROM db_baselines WHERE id = ?`, created.ID).Scan(&rawNotes, &rawPayloadEnc); err != nil {
		t.Fatalf("raw select db_baselines: %v", err)
	}
	if !strings.HasPrefix(rawNotes, "enc:v1:") || strings.Contains(rawNotes, "INC-998877") {
		t.Fatalf("expected encrypted notes in SQLite, got %q", rawNotes)
	}
	if !strings.HasPrefix(rawPayloadEnc, "enc:v1:") || strings.Contains(rawPayloadEnc, "usp_GetOrders") {
		t.Fatalf("expected encrypted payload_enc in SQLite, got prefix %q", rawPayloadEnc[:min(24, len(rawPayloadEnc))])
	}

	// HasBaselineWithContentHash
	exists, err := store.HasBaselineWithContentHash(ctx, created.ContentHash)
	if err != nil || !exists {
		t.Fatalf("expected HasBaselineWithContentHash=true, got %v err=%v", exists, err)
	}

	// ListBaselines with filters
	list, err := store.ListBaselines(ctx, BaselineFilter{
		ServerID: "srv-1",
		Category: BaselineCategoryPreDeploy,
		Search:   "v4.2",
	})
	if err != nil || len(list) != 1 || list[0].Notes != secretNote {
		t.Fatalf("ListBaselines unexpected: len=%d err=%v", len(list), err)
	}

	// GetBaseline decrypts full payload and preserves canonical column order
	detail, err := store.GetBaseline(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetBaseline: %v", err)
	}
	if len(detail.Payload.Objects) != 2 || detail.Payload.Objects[0].Columns[0].Name != "OrderID" {
		t.Fatalf("expected canonical column order OrderID first, got %+v", detail.Payload.Objects)
	}
	if len(detail.Payload.Routines) != 1 || !strings.Contains(detail.Payload.Routines[0].Definition, "usp_GetOrders") {
		t.Fatalf("unexpected routine payload: %+v", detail.Payload.Routines)
	}

	// DeleteBaseline
	if err := store.DeleteBaseline(ctx, created.ID); err != nil {
		t.Fatalf("DeleteBaseline: %v", err)
	}
	if _, err := store.GetBaseline(ctx, created.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows after delete, got %v", err)
	}
}

func TestBaselineIsolationAndSurvivalAfterServerDelete(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	srv := ServerRecord{ID: "srv-del", Name: "LEGACY-SQL", Engine: EnginePostgres, Host: "10.0.0.22", AuthMode: AuthPGPassword}
	if err := store.UpsertServer(ctx, srv); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	dbRec := DatabaseRecord{ID: "db-del", ServerID: "srv-del", Name: "Billing", Accessible: true}
	if err := store.ReplaceServerMeta(ctx, "srv-del", ServerMetaSnapshot{Databases: []DatabaseRecord{dbRec}}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}

	created, err := store.CreateBaseline(ctx, BaselineRecord{
		ServerID:     "srv-del",
		DatabaseID:   "db-del",
		ServerName:   "LEGACY-SQL",
		Engine:       EnginePostgres,
		DatabaseName: "Billing",
		Label:        "Final archive",
		Category:     BaselineCategoryAudit,
	}, sampleBaselinePayload("LEGACY-SQL", "Billing", 100, "2026-12-11T15:10:00Z"))
	if err != nil {
		t.Fatalf("CreateBaseline: %v", err)
	}

	// Delete the server (cascades databases/objects/routines in live catalog).
	if err := store.DeleteServer(ctx, "srv-del"); err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}

	// Baseline MUST survive with ServerID="" and DatabaseID="", preserving frozen metadata and payload.
	detail, err := store.GetBaseline(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetBaseline after DeleteServer failed: %v", err)
	}
	if detail.Baseline.ServerID != "" || detail.Baseline.DatabaseID != "" {
		t.Fatalf("expected NULL->empty server_id/database_id after ON DELETE SET NULL, got srv=%q db=%q", detail.Baseline.ServerID, detail.Baseline.DatabaseID)
	}
	if detail.Baseline.ServerName != "LEGACY-SQL" || detail.Baseline.DatabaseName != "Billing" {
		t.Fatalf("expected frozen names preserved, got %+v", detail.Baseline)
	}
	if len(detail.Payload.Objects) != 2 || len(detail.Payload.Routines) != 1 {
		t.Fatalf("expected frozen payload intact, got objs=%d routines=%d", len(detail.Payload.Objects), len(detail.Payload.Routines))
	}
}

func TestBaselineSchemaHashCrossDBEquivalenceAndImmutability(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	pDesa := sampleBaselinePayload("DEV-SRV", "Sales_DESA", 12, "2026-12-10T10:00:00Z")
	pDesa.SizeMB = 5.0
	pDesa.Annotations = []BaselineAnnotation{{TargetKind: "database", TargetKey: "dev/Sales_DESA", RelativeKey: "Sales_DESA", Notes: "DESA note", Source: "human"}}

	pProd := sampleBaselinePayload("PROD-SRV", "Sales_PROD", 980000, "2026-12-11T16:00:00Z")
	pProd.SizeMB = 42000.0
	pProd.Annotations = nil

	bDesa, err := store.CreateBaseline(ctx, BaselineRecord{
		ServerName: "DEV-SRV", Engine: EngineMSSQL, DatabaseName: "Sales_DESA", Label: "DESA",
	}, pDesa)
	if err != nil {
		t.Fatalf("CreateBaseline DESA: %v", err)
	}
	bProd, err := store.CreateBaseline(ctx, BaselineRecord{
		ServerName: "PROD-SRV", Engine: EngineMSSQL, DatabaseName: "Sales_PROD", Label: "PROD",
	}, pProd)
	if err != nil {
		t.Fatalf("CreateBaseline PROD: %v", err)
	}

	if bDesa.SchemaHash != bProd.SchemaHash {
		t.Fatalf("expected identical SchemaHash across equivalent DESA/PROD schemas, got %s vs %s", bDesa.SchemaHash, bProd.SchemaHash)
	}
	if bDesa.ContentHash == bProd.ContentHash {
		t.Fatalf("expected distinct ContentHash for different server/db/timestamps")
	}

	// UpdateBaselineMeta changes ONLY label, category, and notes; hashes and payload stay immutable.
	updated, err := store.UpdateBaselineMeta(ctx, bProd.ID, "PROD Approved", BaselineCategoryAudit, "Signed off by DBA")
	if err != nil {
		t.Fatalf("UpdateBaselineMeta: %v", err)
	}
	if updated.Label != "PROD Approved" || updated.Category != BaselineCategoryAudit || updated.Notes != "Signed off by DBA" {
		t.Fatalf("meta not updated: %+v", updated)
	}
	if updated.SchemaHash != bProd.SchemaHash || updated.ContentHash != bProd.ContentHash || updated.PayloadBytes != bProd.PayloadBytes || updated.CreatedAt != bProd.CreatedAt {
		t.Fatalf("immutable fields changed: before=%+v after=%+v", bProd, updated)
	}
}

func TestListBaselinesDateRangeFilter(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	dates := []struct {
		label string
		at    string
	}{
		{"Nov baseline", "2026-11-01T10:00:00Z"},
		{"Dec5 end-of-day", "2026-12-05T23:59:59.999999999Z"},
		{"Dec12 morning", "2026-12-12T08:00:00Z"},
	}
	for _, d := range dates {
		if _, err := store.CreateBaseline(ctx, BaselineRecord{
			ServerName:   "PROD-SQL",
			Engine:       EngineMSSQL,
			DatabaseName: "SalesDB",
			Label:        d.label,
			CreatedAt:    d.at,
		}, sampleBaselinePayload("PROD-SQL", "SalesDB", 10, d.at)); err != nil {
			t.Fatalf("CreateBaseline %s: %v", d.label, err)
		}
	}

	got, err := store.ListBaselines(ctx, BaselineFilter{CreatedFrom: "2026-12-01"})
	if err != nil || len(got) != 2 {
		t.Fatalf("CreatedFrom expected 2, got %d err=%v", len(got), err)
	}

	got, err = store.ListBaselines(ctx, BaselineFilter{CreatedTo: "2026-12-05"})
	if err != nil || len(got) != 2 {
		t.Fatalf("CreatedTo expected 2 (including 23:59:59.999999999Z), got %d err=%v", len(got), err)
	}

	got, err = store.ListBaselines(ctx, BaselineFilter{CreatedFrom: "2026-12-01", CreatedTo: "2026-12-05"})
	if err != nil || len(got) != 1 || got[0].Label != "Dec5 end-of-day" {
		t.Fatalf("range expected [Dec5 end-of-day], got %+v err=%v", got, err)
	}

	if _, err := store.ListBaselines(ctx, BaselineFilter{CreatedFrom: "not-a-date"}); err == nil {
		t.Fatalf("expected error for invalid CreatedFrom date")
	}
	if _, err := store.ListBaselines(ctx, BaselineFilter{CreatedTo: "2026/12/05"}); err == nil {
		t.Fatalf("expected error for invalid CreatedTo date")
	}
}
