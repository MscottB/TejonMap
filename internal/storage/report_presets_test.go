package storage

import (
	"context"
	"testing"
)

func TestReportPresetsCRUD(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	if _, err := st.SaveReportPreset(ctx, ReportPresetRecord{Name: "   ", ConfigJSON: "{}"}); err == nil {
		t.Fatalf("expected error for empty name")
	}
	if _, err := st.SaveReportPreset(ctx, ReportPresetRecord{Name: "X", ConfigJSON: "  "}); err == nil {
		t.Fatalf("expected error for empty config_json")
	}
	if err := st.DeleteReportPreset(ctx, " "); err == nil {
		t.Fatalf("expected error for empty id delete")
	}

	b, err := st.SaveReportPreset(ctx, ReportPresetRecord{
		Name:        "Zeta Report",
		Description: "Second",
		ConfigJSON:  `{"template":"cleanup"}`,
	})
	if err != nil {
		t.Fatalf("SaveReportPreset b: %v", err)
	}
	a, err := st.SaveReportPreset(ctx, ReportPresetRecord{
		Name:       "alpha report",
		ConfigJSON: `{"template":"inventory"}`,
	})
	if err != nil {
		t.Fatalf("SaveReportPreset a: %v", err)
	}

	list, err := st.ListReportPresets(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListReportPresets: %+v err=%v", list, err)
	}
	if list[0].ID != a.ID || list[1].ID != b.ID {
		t.Fatalf("expected case-insensitive alphabetical order, got %+v", list)
	}

	updated, err := st.SaveReportPreset(ctx, ReportPresetRecord{
		ID:          b.ID,
		Name:        "Beta Report",
		Description: "Updated",
		ConfigJSON:  `{"template":"migration"}`,
	})
	if err != nil {
		t.Fatalf("SaveReportPreset update: %v", err)
	}
	if updated.CreatedAt != b.CreatedAt {
		t.Fatalf("expected CreatedAt preserved (%q != %q)", updated.CreatedAt, b.CreatedAt)
	}
	if updated.Name != "Beta Report" || updated.ConfigJSON != `{"template":"migration"}` {
		t.Fatalf("unexpected updated preset: %+v", updated)
	}

	if err := st.DeleteReportPreset(ctx, a.ID); err != nil {
		t.Fatalf("DeleteReportPreset: %v", err)
	}
	list, err = st.ListReportPresets(ctx)
	if err != nil || len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("expected only b after delete, got %+v err=%v", list, err)
	}
}
