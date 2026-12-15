package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func TestApplicationsBundleExportRemapAndMerge(t *testing.T) {
	src := newTestHarness(t)
	srvID, _, _, _, _, _ := seedApplicationCatalogFixture(t, src)

	appRec, err := src.svc.SaveApplication(SaveApplicationRequest{
		Name:        "Portal Facturación",
		Kind:        "application",
		Environment: "production",
		Criticality: "critical",
		Owner:       "Finanzas",
		Tags:        []string{"ERP", "DTE"},
		Notes:       "Nota desde origen",
	})
	if err != nil {
		t.Fatalf("SaveApplication src: %v", err)
	}
	if _, err := src.svc.SaveApplicationAssets(SaveApplicationAssetsRequest{
		ApplicationID: appRec.ID,
		Items: []ApplicationAssetInput{
			{
				AssetKind:   "database",
				AssetKey:    storage.AnnotationKeyDatabase(srvID, "FacturacionBD"),
				DisplayName: "FacturacionBD",
				UsageRole:   "owner",
			},
			{
				AssetKind:   "external",
				AssetKey:    "API SII",
				DisplayName: "API SII",
				UsageRole:   "uses",
			},
		},
	}); err != nil {
		t.Fatalf("SaveApplicationAssets src: %v", err)
	}

	bundlePath := filepath.Join(t.TempDir(), "apps-team.tejonmap")
	if _, err := src.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy:     "alice",
		Passphrase:     "super-secret-pass-2026",
		AnonymizeHosts: false,
	}, bundlePath); err != nil {
		t.Fatalf("exportTeamBundleToPath: %v", err)
	}

	// Destination workspace already has the same server under a DIFFERENT local server ID
	// and already has an entry for "Portal Facturación" with local notes/tags to verify non-destructive merge + key remap.
	dst := newTestHarness(t)
	ctx := context.Background()
	localSrvID := "srv-local-99"
	if err := dst.store.UpsertServer(ctx, storage.ServerRecord{
		ID:       localSrvID,
		Name:     "SQL-PROD-01",
		Engine:   storage.EngineMSSQL,
		Host:     "10.10.1.50",
		Port:     1433,
		Username: "tejonmap_ro",
	}); err != nil {
		t.Fatalf("dst UpsertServer: %v", err)
	}
	if _, err := dst.svc.SaveApplication(SaveApplicationRequest{
		Name:        "Portal Facturación",
		Kind:        "application",
		Criticality: "critical",
		Tags:        []string{"LocalTag"},
		Notes:       "Nota local existente",
	}); err != nil {
		t.Fatalf("dst SaveApplication: %v", err)
	}

	preview, err := dst.svc.previewTeamBundleFromPath(bundlePath, PreviewBundleRequest{
		Passphrase: "super-secret-pass-2026",
	})
	if err != nil {
		t.Fatalf("previewTeamBundleFromPath: %v", err)
	}
	if preview.PackageSummary.Applications != 1 || preview.DiffSummary.ApplicationsUpdated != 1 {
		t.Fatalf("expected 1 app in package and 1 updated in diff, got pkg=%+v diff=%+v", preview.PackageSummary, preview.DiffSummary)
	}

	if _, err := dst.svc.importTeamBundleFromPath(bundlePath, ImportTeamBundleRequest{
		Passphrase:         "super-secret-pass-2026",
		ExpectedSHA256:     preview.ContentSHA256,
		Policy:             "keep_newer",
		AnnotationStrategy: "combine",
		ImportMode:         "merge",
		ServerMapping:      map[string]string{srvID: localSrvID},
	}); err != nil {
		t.Fatalf("importTeamBundleFromPath: %v", err)
	}

	apps, err := dst.svc.ListApplications(storage.ApplicationFilter{})
	if err != nil {
		t.Fatalf("dst ListApplications: %v", err)
	}
	if len(apps) != 1 {
		t.Fatalf("expected 1 merged app, got %d", len(apps))
	}
	if !strings.Contains(apps[0].Notes, "Nota local existente") || !strings.Contains(apps[0].Notes, "Nota desde origen") {
		t.Fatalf("expected combined notes, got %q", apps[0].Notes)
	}
	if apps[0].Owner != "Finanzas" {
		t.Fatalf("expected missing owner filled from bundle, got %q", apps[0].Owner)
	}

	detail, err := dst.svc.GetApplicationDetail(apps[0].ID)
	if err != nil {
		t.Fatalf("dst GetApplicationDetail: %v", err)
	}
	if len(detail.Assets) != 2 {
		t.Fatalf("expected 2 merged assets, got %+v", detail.Assets)
	}
	foundRemappedDB := false
	for _, a := range detail.Assets {
		if a.AssetKind == "database" && a.AssetKey == storage.AnnotationKeyDatabase(localSrvID, "FacturacionBD") && a.Resolved {
			foundRemappedDB = true
		}
	}
	if !foundRemappedDB {
		t.Fatalf("expected database asset key remapped to %s/FacturacionBD and resolved, got %+v", localSrvID, detail.Assets)
	}
}
