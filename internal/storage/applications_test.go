package storage

import (
	"context"
	"strings"
	"testing"
)

func TestApplicationsCRUDAndEncryptionAtRest(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	created, err := st.SaveApplication(ctx, ApplicationRecord{
		Name:        "Portal Facturación",
		Kind:        "application",
		Environment: "production",
		Criticality: "critical",
		Lifecycle:   "active",
		Owner:       "Equipo Finanzas (ana@corp.local)",
		RepoURL:     "https://git.corp.local/finanzas/portal",
		Tags:        []string{"ERP", "erp", "Facturación", "  "},
		Notes:       "Emite documentos tributarios diarios.",
	})
	if err != nil {
		t.Fatalf("SaveApplication create: %v", err)
	}
	if created.ID == "" || created.Slug != "portal-facturacion" {
		t.Fatalf("unexpected created app: %+v", created)
	}
	if len(created.Tags) != 2 {
		t.Fatalf("expected deduplicated tags, got %+v", created.Tags)
	}

	// Verify encryption at rest in SQLite for owner, repo_url, notes.
	var rawOwner, rawRepo, rawNotes string
	if err := st.db.QueryRowContext(ctx, `SELECT owner, repo_url, notes FROM applications WHERE id = ?`, created.ID).Scan(&rawOwner, &rawRepo, &rawNotes); err != nil {
		t.Fatalf("raw query: %v", err)
	}
	if strings.Contains(rawOwner, "ana@corp.local") || strings.Contains(rawRepo, "git.corp.local") || strings.Contains(rawNotes, "tributarios") {
		t.Fatalf("expected encrypted fields at rest, got owner=%q repo=%q notes=%q", rawOwner, rawRepo, rawNotes)
	}

	// Reject duplicate slug.
	if _, err := st.SaveApplication(ctx, ApplicationRecord{Name: "portal facturacion"}); err == nil {
		t.Fatalf("expected duplicate slug error")
	}

	// Update existing application.
	created.Lifecycle = "maintenance"
	created.Owner = "Gerencia TI"
	updated, err := st.SaveApplication(ctx, created)
	if err != nil {
		t.Fatalf("SaveApplication update: %v", err)
	}
	if updated.Lifecycle != "maintenance" || updated.Owner != "Gerencia TI" {
		t.Fatalf("unexpected updated app: %+v", updated)
	}

	// Link assets in batch + verify idempotent upsert.
	assets, err := st.UpsertApplicationAssetsBatch(ctx, created.ID, []ApplicationAssetRecord{
		{
			AssetKind:   "database",
			AssetKey:    AnnotationKeyDatabase("srv-1", "FacturacionDB"),
			DisplayName: "FacturacionDB",
			UsageRole:   "owner",
			Notes:       "BD principal",
		},
		{
			AssetKind:   "object",
			AssetKey:    AnnotationKeyObject("srv-1", "FacturacionDB", "dbo", "Facturas"),
			DisplayName: "dbo.Facturas",
			UsageRole:   "read_write",
		},
		{
			AssetKind:   "external",
			AssetKey:    "API SII",
			DisplayName: "API SII",
			UsageRole:   "uses",
		},
	})
	if err != nil {
		t.Fatalf("UpsertApplicationAssetsBatch: %v", err)
	}
	if len(assets) != 3 {
		t.Fatalf("expected 3 assets, got %d", len(assets))
	}

	// Upsert same asset updates role without duplicating.
	relinked, err := st.UpsertApplicationAsset(ctx, ApplicationAssetRecord{
		ApplicationID: created.ID,
		AssetKind:     "database",
		AssetKey:      AnnotationKeyDatabase("srv-1", "FacturacionDB"),
		DisplayName:   "FacturacionDB",
		UsageRole:     "read_write",
		Notes:         "Actualizado",
	})
	if err != nil {
		t.Fatalf("UpsertApplicationAsset update: %v", err)
	}
	if relinked.ID != assets[0].ID || relinked.UsageRole != "read_write" {
		t.Fatalf("expected idempotent update on same ID, got %+v vs %+v", relinked, assets[0])
	}

	// Search by decrypted owner & filter by criticality.
	found, err := st.ListApplications(ctx, ApplicationFilter{Search: "Gerencia TI", Criticality: "critical"})
	if err != nil {
		t.Fatalf("ListApplications: %v", err)
	}
	if len(found) != 1 || found[0].AssetCount != 3 {
		t.Fatalf("expected 1 app with asset_count=3, got %+v", found)
	}

	// Reverse lookup by asset.
	byAsset, err := st.ListApplicationsForAsset(ctx, "object", AnnotationKeyObject("srv-1", "FacturacionDB", "dbo", "Facturas"))
	if err != nil {
		t.Fatalf("ListApplicationsForAsset: %v", err)
	}
	if len(byAsset) != 1 || byAsset[0].ID != created.ID {
		t.Fatalf("expected reverse lookup to find app, got %+v", byAsset)
	}

	// Delete application cascades to application_assets.
	if err := st.DeleteApplication(ctx, created.ID); err != nil {
		t.Fatalf("DeleteApplication: %v", err)
	}
	remainingAssets, err := st.ListApplicationAssets(ctx, "")
	if err != nil {
		t.Fatalf("ListApplicationAssets after delete: %v", err)
	}
	if len(remainingAssets) != 0 {
		t.Fatalf("expected 0 remaining assets after cascade delete, got %d", len(remainingAssets))
	}
}

func TestG19ApplicationCDoesNotMergeIntoLegacyCSharpSlug(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)
	defer st.Close()

	// Seed pre-N7 legacy "C#" with stale slug "c".
	if _, err := st.db.ExecContext(ctx, `
		INSERT INTO applications (id, name, slug, kind, environment, criticality, lifecycle, owner, repo_url, tags_json, notes, created_at, updated_at)
		VALUES ('app-csharp', 'C#', 'c', 'application', 'production', 'medium', 'active', '', '', '[]', '', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')
	`); err != nil {
		t.Fatalf("seed legacy C#: %v", err)
	}

	// FindApplicationMatch("C", "c") must NOT match legacy "C#".
	if match, found, err := st.FindApplicationMatch(ctx, "C", "c"); err != nil {
		t.Fatalf("FindApplicationMatch(C): %v", err)
	} else if found {
		t.Fatalf("G19.4 expected 'C' NOT to match legacy 'C#', got %+v", match)
	}

	// FindApplicationMatch("C#", "c-sharp") MUST still match legacy "C#" by name.
	if match, found, err := st.FindApplicationMatch(ctx, "C#", "c-sharp"); err != nil || !found || match.ID != "app-csharp" {
		t.Fatalf("G19.4 expected 'C#' to match legacy row by name, got %+v found=%v err=%v", match, found, err)
	}

	// Saving "C" must succeed alongside legacy "C#" (healing legacy slug to "c-sharp").
	cApp, err := st.SaveApplication(ctx, ApplicationRecord{Name: "C", Kind: "application"})
	if err != nil {
		t.Fatalf("G19.4 SaveApplication(C) failed against legacy C# slug 'c': %v", err)
	}
	if cApp.ID == "app-csharp" || cApp.Slug != "c" {
		t.Fatalf("unexpected saved C app: %+v", cApp)
	}
	csharp, err := st.GetApplication(ctx, "app-csharp")
	if err != nil {
		t.Fatalf("GetApplication(app-csharp): %v", err)
	}
	if csharp.Slug != "c-sharp" {
		t.Fatalf("expected legacy C# slug healed to 'c-sharp', got %q", csharp.Slug)
	}

	// Accent-folded matching ("Facturacion" -> "Facturación") must keep working.
	if _, err := st.SaveApplication(ctx, ApplicationRecord{Name: "Facturación", Kind: "application"}); err != nil {
		t.Fatalf("SaveApplication(Facturación): %v", err)
	}
	if match, found, err := st.FindApplicationMatch(ctx, "Facturacion", NormalizeApplicationSlug("Facturacion")); err != nil || !found || match.Name != "Facturación" {
		t.Fatalf("expected Facturacion to match Facturación, got %+v found=%v err=%v", match, found, err)
	}
}
