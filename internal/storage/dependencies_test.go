package storage

import (
	"context"
	"testing"
)

func TestCatalogDependenciesCRUDAndEncryptionAndDeleteServerCleanup(t *testing.T) {
	ctx := context.Background()
	st, _, _ := openTestStore(t)

	// Seed srv-1, srv-10, and srv-2 so prefix boundary and DeleteServer cleanup can be verified.
	for _, s := range []ServerRecord{
		{ID: "srv-1", Name: "SQL1", Engine: EngineMSSQL, Host: "10.0.0.1", Port: 1433, AuthMode: AuthSQL, Username: "ro", TLSMode: TLSTrue},
		{ID: "srv-10", Name: "SQL10", Engine: EngineMSSQL, Host: "10.0.0.10", Port: 1433, AuthMode: AuthSQL, Username: "ro", TLSMode: TLSTrue},
		{ID: "srv-2", Name: "PG2", Engine: EnginePostgres, Host: "10.0.0.2", Port: 5432, AuthMode: AuthSQL, Username: "ro", TLSMode: TLSTrue},
	} {
		if err := st.UpsertServer(ctx, s); err != nil {
			t.Fatalf("save server %s: %v", s.ID, err)
		}
	}

	dep, err := st.UpsertCatalogDependency(ctx, CatalogDependencyRecord{
		SourceKind: "object",
		SourceKey:  AnnotationKeyObject("srv-1", "ERP", "dbo", "Orders"),
		TargetKind: "object",
		TargetKey:  AnnotationKeyObject("srv-2", "Billing", "public", "invoices"),
		Notes:      "Confidencial proceso nocturno facturación",
	})
	if err != nil {
		t.Fatalf("upsert dependency: %v", err)
	}
	if dep.ID == "" || dep.Source != "human" || dep.UpdatedAt == "" {
		t.Fatalf("unexpected upserted dep defaults: %+v", dep)
	}

	// Verify notes is encrypted at rest in raw SQLite.
	var rawNotes string
	if err := st.db.QueryRowContext(ctx, `SELECT notes FROM catalog_dependencies WHERE id = ?`, dep.ID).Scan(&rawNotes); err != nil {
		t.Fatalf("query raw notes: %v", err)
	}
	if rawNotes == dep.Notes || rawNotes == "" {
		t.Fatalf("expected encrypted notes at rest, got %q", rawNotes)
	}

	// Upsert with same unique pair updates notes and preserves ID.
	updated, err := st.UpsertCatalogDependency(ctx, CatalogDependencyRecord{
		SourceKind: "object",
		SourceKey:  dep.SourceKey,
		TargetKind: "object",
		TargetKey:  dep.TargetKey,
		Notes:      "Actualizado ETL 02:00",
	})
	if err != nil {
		t.Fatalf("update dependency: %v", err)
	}
	if updated.ID != dep.ID || updated.Notes != "Actualizado ETL 02:00" {
		t.Fatalf("expected pair uniqueness preserving id, got %+v", updated)
	}

	// Add dependency on srv-10 (must NOT match srv-1 prefix) and external target on srv-2.
	dep10, err := st.UpsertCatalogDependency(ctx, CatalogDependencyRecord{
		SourceKind: "database",
		SourceKey:  AnnotationKeyDatabase("srv-10", "Logs"),
		TargetKind: "external",
		TargetKey:  "SIEM corporativo",
		Notes:      "Exporta logs diarios",
	})
	if err != nil {
		t.Fatalf("upsert dep10: %v", err)
	}

	// Prefix filtering: "srv-1" returns dep but NOT dep10; "srv-2" returns dep as target_key match.
	srv1Deps, err := st.ListCatalogDependencies(ctx, "srv-1")
	if err != nil {
		t.Fatalf("list srv-1 deps: %v", err)
	}
	if len(srv1Deps) != 1 || srv1Deps[0].ID != dep.ID || srv1Deps[0].Notes != "Actualizado ETL 02:00" {
		t.Fatalf("unexpected srv-1 prefix deps: %+v", srv1Deps)
	}

	srv2Deps, err := st.ListCatalogDependencies(ctx, "srv-2")
	if err != nil {
		t.Fatalf("list srv-2 deps: %v", err)
	}
	if len(srv2Deps) != 1 || srv2Deps[0].ID != dep.ID {
		t.Fatalf("expected srv-2 to match dep via target_key, got %+v", srv2Deps)
	}

	// DeleteServer on srv-2 deletes dep (target_key belongs to srv-2) and preserves dep10.
	if err := st.DeleteServer(ctx, "srv-2"); err != nil {
		t.Fatalf("delete srv-2: %v", err)
	}
	allDeps, err := st.ListCatalogDependencies(ctx, "")
	if err != nil {
		t.Fatalf("list all deps after DeleteServer: %v", err)
	}
	if len(allDeps) != 1 || allDeps[0].ID != dep10.ID {
		t.Fatalf("expected only dep10 after srv-2 delete, got %+v", allDeps)
	}

	if err := st.DeleteCatalogDependency(ctx, dep10.ID); err != nil {
		t.Fatalf("delete dep10: %v", err)
	}
	afterDel, err := st.ListCatalogDependencies(ctx, "")
	if err != nil {
		t.Fatalf("list after explicit delete: %v", err)
	}
	if len(afterDel) != 0 {
		t.Fatalf("expected 0 deps after delete, got %d", len(afterDel))
	}
}
