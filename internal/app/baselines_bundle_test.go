package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func TestTeamBundleOptionalBaselinesAndSHA256Deduplication(t *testing.T) {
	ctx := context.Background()

	hSrc := newTestHarness(t)
	defer hSrc.svc.Shutdown(ctx)
	srv, dbID := seedBaselineCatalog(t, hSrc)

	bl, err := hSrc.svc.CreateDatabaseBaseline(CreateBaselineRequest{
		ServerID:           srv.ID,
		DatabaseID:         dbID,
		Label:              "Release Q4",
		Category:           storage.BaselineCategoryPreDeploy,
		Notes:              "Ticket CHG-777",
		IncludeAnnotations: true,
	})
	if err != nil {
		t.Fatalf("CreateDatabaseBaseline: %v", err)
	}

	// 1. Export WITHOUT baselines -> PackageSummary.Baselines == 0
	noBlPath := filepath.Join(t.TempDir(), "no-baselines.tejonmap")
	if _, err := hSrc.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy:       "Ana",
		Passphrase:       "StrongPass!2026",
		AnonymizeHosts:   false,
		IncludeBaselines: false,
	}, noBlPath); err != nil {
		t.Fatalf("exportTeamBundleToPath without baselines: %v", err)
	}

	hDst := newTestHarness(t)
	defer hDst.svc.Shutdown(ctx)
	prevNoBl, err := hDst.svc.previewTeamBundleFromPath(noBlPath, PreviewBundleRequest{Passphrase: "StrongPass!2026"})
	if err != nil {
		t.Fatalf("preview without baselines: %v", err)
	}
	if prevNoBl.PackageSummary.Baselines != 0 {
		t.Fatalf("expected 0 baselines when IncludeBaselines=false, got %d", prevNoBl.PackageSummary.Baselines)
	}

	// 2. Export WITH baselines + AnonymizeHosts=true -> imported cleanly and server name anonymized
	withBlPath := filepath.Join(t.TempDir(), "with-baselines.tejonmap")
	if _, err := hSrc.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy:       "Ana",
		Passphrase:       "StrongPass!2026",
		AnonymizeHosts:   true,
		IncludeBaselines: true,
	}, withBlPath); err != nil {
		t.Fatalf("exportTeamBundleToPath with baselines: %v", err)
	}

	prev1, err := hDst.svc.previewTeamBundleFromPath(withBlPath, PreviewBundleRequest{Passphrase: "StrongPass!2026"})
	if err != nil {
		t.Fatalf("preview with baselines: %v", err)
	}
	if prev1.PackageSummary.Baselines != 1 || prev1.DiffSummary.BaselinesAdded != 1 || prev1.DiffSummary.BaselinesSkipped != 0 {
		t.Fatalf("unexpected preview summary: pkg=%+v diff=%+v", prev1.PackageSummary, prev1.DiffSummary)
	}

	if _, err := hDst.svc.importTeamBundleFromPath(withBlPath, ImportTeamBundleRequest{
		Passphrase:     "StrongPass!2026",
		ExpectedSHA256: prev1.ContentSHA256,
		ImportMode:     "merge",
	}); err != nil {
		t.Fatalf("importTeamBundleFromPath: %v", err)
	}

	dstList, err := hDst.svc.ListDatabaseBaselines(storage.BaselineFilter{})
	if err != nil || len(dstList) != 1 {
		t.Fatalf("expected 1 imported baseline, got len=%d err=%v", len(dstList), err)
	}
	if dstList[0].Label != "Release Q4" || len(dstList[0].SchemaHash) != 64 || dstList[0].SchemaHash == bl.SchemaHash {
		t.Fatalf("imported baseline mismatch: %+v", dstList[0])
	}
	if strings.Contains(dstList[0].ServerName, "PROD-ERP") {
		t.Fatalf("expected anonymized server name inside bundled baseline, got %q", dstList[0].ServerName)
	}

	// 3. Re-export a slightly different bundle containing the SAME baseline -> preview reports BaselinesSkipped == 1 and merge does NOT duplicate!
	secondPath := filepath.Join(t.TempDir(), "with-baselines-2.tejonmap")
	if _, err := hSrc.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy:       "Ana-v2",
		Passphrase:       "StrongPass!2026",
		AnonymizeHosts:   true,
		IncludeBaselines: true,
	}, secondPath); err != nil {
		t.Fatalf("exportTeamBundleToPath second: %v", err)
	}
	// Modify local baseline label first to prove deduplication never overwrites local edits!
	if _, err := hDst.svc.UpdateDatabaseBaselineMeta(UpdateBaselineMetaRequest{
		ID:       dstList[0].ID,
		Label:    "Local Custom Label",
		Category: storage.BaselineCategoryAudit,
		Notes:    "Local note preserved",
	}); err != nil {
		t.Fatalf("UpdateDatabaseBaselineMeta: %v", err)
	}

	// Add an annotation in hSrc so bundle ContentSHA256 is distinct and merge actually runs.
	if _, err := hSrc.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "server",
		TargetKey:  storage.AnnotationKeyServer(srv.ID),
		Notes:      "Trigger distinct bundle hash",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation: %v", err)
	}
	if _, err := hSrc.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy:       "Ana-v2",
		Passphrase:       "StrongPass!2026",
		AnonymizeHosts:   true,
		IncludeBaselines: true,
	}, secondPath); err != nil {
		t.Fatalf("exportTeamBundleToPath second distinct: %v", err)
	}

	prev2, err := hDst.svc.previewTeamBundleFromPath(secondPath, PreviewBundleRequest{Passphrase: "StrongPass!2026"})
	if err != nil {
		t.Fatalf("preview second: %v", err)
	}
	if prev2.DiffSummary.BaselinesSkipped != 1 || prev2.DiffSummary.BaselinesAdded != 0 {
		t.Fatalf("expected BaselinesSkipped=1 BaselinesAdded=0, got %+v", prev2.DiffSummary)
	}
	if _, err := hDst.svc.importTeamBundleFromPath(secondPath, ImportTeamBundleRequest{
		Passphrase:     "StrongPass!2026",
		ExpectedSHA256: prev2.ContentSHA256,
		ImportMode:     "merge",
	}); err != nil {
		t.Fatalf("import second: %v", err)
	}

	afterList, err := hDst.svc.ListDatabaseBaselines(storage.BaselineFilter{})
	if err != nil || len(afterList) != 1 || afterList[0].Label != "Local Custom Label" {
		t.Fatalf("expected 1 baseline with local label untouched, got %+v err=%v", afterList, err)
	}
}
