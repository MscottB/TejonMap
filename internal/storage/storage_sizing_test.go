package storage

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"tejonmap/internal/secrets"
)

func TestDatabaseStorageRoundTripPreservesOtherKeys(t *testing.T) {
	base := `{"compatibility_level":160,"recovery_model":"FULL","schema_fingerprint":"v2:10:2026-01-01"}`
	merged := WithDatabaseStorage(base, DatabaseStorageInfo{
		DataMB:     123.456,
		IndexMB:    18.124,
		LogMB:      -5,
		DataFreeMB: math.NaN(),
		MeasuredAt: "2026-12-21T18:00:00Z",
	})
	if !strings.Contains(merged, `"compatibility_level":160`) || !strings.Contains(merged, `"schema_fingerprint":"v2:10:2026-01-01"`) {
		t.Fatalf("existing metadata keys lost: %s", merged)
	}
	got, ok := ExtractDatabaseStorage(merged)
	if !ok {
		t.Fatalf("expected ExtractDatabaseStorage ok=true for %s", merged)
	}
	if got.DataMB != 123.456 || got.IndexMB != 18.124 || got.LogMB != 0 || got.DataFreeMB != 0 || got.MeasuredAt != "2026-12-21T18:00:00Z" {
		t.Fatalf("unexpected DatabaseStorageInfo: %+v", got)
	}
	if WithDatabaseStorage(base, DatabaseStorageInfo{}) != base {
		t.Fatalf("empty DatabaseStorageInfo must not alter MetadataJSON")
	}
	if _, ok := ExtractDatabaseStorage("{invalid"); ok {
		t.Fatalf("malformed JSON must return ok=false")
	}
}

func TestRoundStorageMBFourDecimalPrecision(t *testing.T) {
	if got := RoundStorageMB(8192.0 / 1048576.0); got != 0.0078 {
		t.Fatalf("8 KB = %v, want 0.0078", got)
	}
	if got := RoundStorageMB(16384.0 / 1048576.0); got != 0.0156 {
		t.Fatalf("16 KB = %v, want 0.0156", got)
	}
	if got := RoundStorageMB(4096.0 / 1048576.0); got != 0.0039 {
		t.Fatalf("4 KB = %v, want 0.0039", got)
	}
}

func TestObjectStorageRoundTripAndTotalFallback(t *testing.T) {
	base := WithViewDefinitionHash("", "abc123")
	merged := WithObjectStorage(base, ObjectStorageInfo{
		DataMB:  10.234,
		IndexMB: 2.5,
		LobMB:   math.Inf(1),
		ColumnAvgWidth: map[string]int{
			"payload": 512,
			"empty":   0,
			"neg":     -4,
			" ":       10,
		},
	})
	if ExtractViewDefinitionHash(merged) != "abc123" {
		t.Fatalf("view_def_hash must be preserved: %s", merged)
	}
	got, ok := ExtractObjectStorage(merged)
	if !ok {
		t.Fatalf("expected ExtractObjectStorage ok=true")
	}
	if got.DataMB != 10.234 || got.IndexMB != 2.5 || got.LobMB != 0 || got.TotalMB != 0 {
		t.Fatalf("unexpected ObjectStorageInfo: %+v", got)
	}
	if len(got.ColumnAvgWidth) != 1 || got.ColumnAvgWidth["payload"] != 512 {
		t.Fatalf("expected only positive trimmed col_avg_width entries, got %+v", got.ColumnAvgWidth)
	}
	if total := ObjectTotalSizeMB(merged); total != 12.734 {
		t.Fatalf("ObjectTotalSizeMB fallback = %v, want 12.734", total)
	}

	explicit := WithObjectStorage("", ObjectStorageInfo{TotalMB: 99.9, DataMB: 10, IndexMB: 5})
	if total := ObjectTotalSizeMB(explicit); total != 99.9 {
		t.Fatalf("ObjectTotalSizeMB explicit = %v, want 99.9", total)
	}
	if total := ObjectTotalSizeMB(""); total != 0 {
		t.Fatalf("ObjectTotalSizeMB empty = %v, want 0", total)
	}
}

func TestUpdateDatabaseStorageSizingAndPreserveObjectStorage(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	v, err := secrets.NewVault(filepath.Join(dir, "vault"), newMemKeyring(), xorProtector{mask: 0x33})
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	st, err := Open(filepath.Join(dir, "sizing.db"), v)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	if err := st.UpsertServer(ctx, ServerRecord{
		ID: "srv-1", Name: "pg-1", Engine: EnginePostgres, Host: "127.0.0.1", Port: 5432, AuthMode: AuthPGPassword, TLSMode: TLSDisable,
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := st.ReplaceServerMeta(ctx, "srv-1", ServerMetaSnapshot{
		Databases: []DatabaseRecord{
			{ID: "db-1", ServerID: "srv-1", Name: "analytics", State: "ONLINE", Accessible: true, SizeMB: 10, MetadataJSON: `{"schema_fingerprint":"fp1"}`},
		},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	objs := []DBObjectRecord{
		{ID: "gp", DatabaseID: "db-1", SchemaName: "public", Name: "events", ObjectType: "partitioned_table", ContentHash: "h-gp"},
		{ID: "p26", DatabaseID: "db-1", SchemaName: "public", Name: "events_2026", ObjectType: "partitioned_table", ParentObjectID: "gp", ContentHash: "h-p26"},
		{ID: "leaf1", DatabaseID: "db-1", SchemaName: "public", Name: "events_2026_01", ObjectType: "partition", ParentObjectID: "p26", ContentHash: "h-l1"},
		{ID: "leaf2", DatabaseID: "db-1", SchemaName: "public", Name: "events_2026_02", ObjectType: "partition", ParentObjectID: "p26", ContentHash: "h-l2"},
		{ID: "tbl", DatabaseID: "db-1", SchemaName: "public", Name: "Users", ObjectType: "table", MetadataJSON: WithViewDefinitionHash("", "vh1"), ContentHash: "h-tbl"},
	}
	if err := st.ReplaceDatabaseSnapshot(ctx, "db-1", DatabaseSnapshot{ServerID: "srv-1", Objects: objs}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	err = st.UpdateDatabaseStorageSizing(ctx, "db-1", EnginePostgres, 12.3456, &DatabaseStorageInfo{
		DataMB: 10.1, IndexMB: 2.2456, MeasuredAt: "2026-12-22T12:00:00Z",
	}, []ObjectStorageEntry{
		{SchemaName: "public", ObjectName: "events_2026_01", Storage: ObjectStorageInfo{TotalMB: 3.5, DataMB: 3.0, IndexMB: 0.5}},
		{SchemaName: "public", ObjectName: "events_2026_02", Storage: ObjectStorageInfo{TotalMB: 1.25, DataMB: 1.0, IndexMB: 0.25}},
		{SchemaName: "public", ObjectName: "Users", Storage: ObjectStorageInfo{TotalMB: 0.0078, DataMB: 0.0078, ColumnAvgWidth: map[string]int{"name": 16}}},
		// Must NOT match case-sensitive Postgres "Users"
		{SchemaName: "public", ObjectName: "users", Storage: ObjectStorageInfo{TotalMB: 99, DataMB: 99}},
	})
	if err != nil {
		t.Fatalf("UpdateDatabaseStorageSizing: %v", err)
	}

	dbs, err := st.ListDatabases(ctx, "srv-1")
	if err != nil || len(dbs) != 1 {
		t.Fatalf("ListDatabases: %v len=%d", err, len(dbs))
	}
	if dbs[0].SizeMB != 12.3456 || !strings.Contains(dbs[0].MetadataJSON, `"schema_fingerprint":"fp1"`) {
		t.Fatalf("unexpected DB sizing/metadata: %+v", dbs[0])
	}
	dbInfo, ok := ExtractDatabaseStorage(dbs[0].MetadataJSON)
	if !ok || dbInfo.DataMB != 10.1 || dbInfo.IndexMB != 2.2456 {
		t.Fatalf("unexpected DatabaseStorageInfo: ok=%v info=%+v", ok, dbInfo)
	}

	gotObjs, err := st.ListDBObjects(ctx, "db-1")
	if err != nil {
		t.Fatalf("ListDBObjects: %v", err)
	}
	byID := map[string]DBObjectRecord{}
	for _, o := range gotObjs {
		byID[o.ID] = o
	}
	if byID["gp"].ContentHash != "h-gp" || byID["tbl"].ContentHash != "h-tbl" {
		t.Fatalf("content_hash must not change during sizing update")
	}
	if ExtractViewDefinitionHash(byID["tbl"].MetadataJSON) != "vh1" {
		t.Fatalf("view_def_hash must be preserved: %s", byID["tbl"].MetadataJSON)
	}
	gpInfo, ok := ExtractObjectStorage(byID["gp"].MetadataJSON)
	if !ok || gpInfo.TotalMB != 4.75 || gpInfo.DataMB != 4.0 || gpInfo.IndexMB != 0.75 {
		t.Fatalf("expected 3-level grandparent rollup 4.75 MB, got ok=%v info=%+v", ok, gpInfo)
	}
	p26Info, ok := ExtractObjectStorage(byID["p26"].MetadataJSON)
	if !ok || p26Info.TotalMB != 4.75 {
		t.Fatalf("expected mid-level parent rollup 4.75 MB, got ok=%v info=%+v", ok, p26Info)
	}
	tblInfo, ok := ExtractObjectStorage(byID["tbl"].MetadataJSON)
	if !ok || tblInfo.TotalMB != 0.0078 || tblInfo.ColumnAvgWidth["name"] != 16 {
		t.Fatalf("expected exact-case Users sizing 0.0078 MB, got ok=%v info=%+v", ok, tblInfo)
	}

	// PreserveObjectStorage keeps prior sizing when incoming objects lack storage metadata (LowImpact).
	if err := st.ReplaceDatabaseSnapshot(ctx, "db-1", DatabaseSnapshot{
		ServerID:              "srv-1",
		Objects:               objs,
		PreserveObjectStorage: true,
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot preserve sizing: %v", err)
	}
	after, err := st.ListDBObjects(ctx, "db-1")
	if err != nil {
		t.Fatalf("ListDBObjects after preserve: %v", err)
	}
	for _, o := range after {
		if o.ID == "tbl" {
			info, ok := ExtractObjectStorage(o.MetadataJSON)
			if !ok || info.TotalMB != 0.0078 {
				t.Fatalf("PreserveObjectStorage lost tbl sizing: ok=%v info=%+v", ok, info)
			}
		}
		if o.ID == "gp" {
			info, ok := ExtractObjectStorage(o.MetadataJSON)
			if !ok || info.TotalMB != 4.75 {
				t.Fatalf("PreserveObjectStorage lost gp sizing: ok=%v info=%+v", ok, info)
			}
		}
	}
}
