package storage

import (
	"math"
	"strings"
	"testing"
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
	if got.DataMB != 123.46 || got.IndexMB != 18.12 || got.LogMB != 0 || got.DataFreeMB != 0 || got.MeasuredAt != "2026-12-21T18:00:00Z" {
		t.Fatalf("unexpected DatabaseStorageInfo: %+v", got)
	}
	if WithDatabaseStorage(base, DatabaseStorageInfo{}) != base {
		t.Fatalf("empty DatabaseStorageInfo must not alter MetadataJSON")
	}
	if _, ok := ExtractDatabaseStorage("{invalid"); ok {
		t.Fatalf("malformed JSON must return ok=false")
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
	if got.DataMB != 10.23 || got.IndexMB != 2.5 || got.LobMB != 0 || got.TotalMB != 0 {
		t.Fatalf("unexpected ObjectStorageInfo: %+v", got)
	}
	if len(got.ColumnAvgWidth) != 1 || got.ColumnAvgWidth["payload"] != 512 {
		t.Fatalf("expected only positive trimmed col_avg_width entries, got %+v", got.ColumnAvgWidth)
	}
	if total := ObjectTotalSizeMB(merged); total != 12.73 {
		t.Fatalf("ObjectTotalSizeMB fallback = %v, want 12.73", total)
	}

	explicit := WithObjectStorage("", ObjectStorageInfo{TotalMB: 99.9, DataMB: 10, IndexMB: 5})
	if total := ObjectTotalSizeMB(explicit); total != 99.9 {
		t.Fatalf("ObjectTotalSizeMB explicit = %v, want 99.9", total)
	}
	if total := ObjectTotalSizeMB(""); total != 0 {
		t.Fatalf("ObjectTotalSizeMB empty = %v, want 0", total)
	}
}
