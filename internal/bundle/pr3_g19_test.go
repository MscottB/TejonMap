package bundle

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tejonmap/internal/storage"
)

func TestG19BundleMergePreservesServerLinksMetadataAndDepNotes(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)
	defer st.Close()

	// Seed local server with linked server + job_step, DB with metadata_json keys, and dependency with human note.
	if err := st.UpsertServer(ctx, storage.ServerRecord{
		ID:            "srv-1",
		Name:          "PROD-SQL",
		Engine:        storage.EngineMSSQL,
		Host:          "10.0.0.10",
		Port:          1433,
		LastScannedAt: "2026-12-01T10:00:00Z",
	}); err != nil {
		t.Fatalf("UpsertServer: %v", err)
	}
	if err := st.ReplaceServerMeta(ctx, "srv-1", storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{
			ID:           "db-1",
			ServerID:     "srv-1",
			Name:         "Sales",
			State:        "ONLINE",
			Accessible:   true,
			SizeMB:       125.5,
			MetadataJSON: `{"schema_fingerprint":"fp-local","size_measured":true,"storage":{"data_mb":100,"index_mb":25.5}}`,
			LastSeenAt:   "2026-12-01T10:00:00Z",
		}},
		ExternalLinks: []storage.ExternalLinkRecord{
			{ID: "lnk-1", SourceServerID: "srv-1", LinkType: "linked_server", Name: "ERP_LINK", TargetHost: "erp.local"},
			{ID: "job-1", SourceServerID: "srv-1", LinkType: "job_step", Name: "NightlyETL", Provider: "sql_agent"},
		},
		ScannedAt: "2026-12-01T10:00:00Z",
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := st.ReplaceDatabaseSnapshot(ctx, "db-1", storage.DatabaseSnapshot{
		ServerID: "srv-1",
		Objects:  []storage.DBObjectRecord{{ID: "obj-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "Orders", ObjectType: "TABLE"}},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}
	if _, err := st.UpsertCatalogDependency(ctx, storage.CatalogDependencyRecord{
		SourceKind: "object",
		SourceKey:  "srv-1/Sales/dbo.Orders",
		TargetKind: "external",
		TargetKey:  "CRM",
		Notes:      "Nota local importante",
		Source:     "human",
		UpdatedAt:  "2026-12-01T10:00:00Z",
	}); err != nil {
		t.Fatalf("UpsertCatalogDependency: %v", err)
	}

	// Build a newer bundle that omits server links, replaces DB metadata_json with a partial object,
	// and carries the same dependency with empty notes.
	ds := BundleDataset{
		Servers: []storage.ServerRecord{{
			ID: "srv-1", Name: "PROD-SQL", Engine: storage.EngineMSSQL, Host: "10.0.0.10", Port: 1433, LastScannedAt: "2026-12-02T10:00:00Z",
		}},
		Databases: []storage.DatabaseRecord{{
			ID: "db-1", ServerID: "srv-1", Name: "Sales", State: "ONLINE", Accessible: true, SizeMB: 130,
			MetadataJSON: `{"bundle_key":"from-bundle"}`, LastSeenAt: "2026-12-02T10:00:00Z",
		}},
		Objects: []storage.DBObjectRecord{{ID: "obj-1", DatabaseID: "db-1", SchemaName: "dbo", Name: "Orders", ObjectType: "TABLE"}},
		Dependencies: []storage.CatalogDependencyRecord{{
			SourceKind: "object",
			SourceKey:  "srv-1/Sales/dbo.Orders",
			TargetKind: "external",
			TargetKey:  "CRM",
			Notes:      "",
			Source:     "human",
			UpdatedAt:  "2026-12-02T10:00:00Z",
		}},
		ScanTimestamps: map[string]string{"srv-1": "2026-12-02T10:00:00Z"},
	}
	raw, err := ExportBundle(ds, ExportOptions{ExportedBy: "bob", Passphrase: "strong-passphrase"})
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}

	linksBefore, err := st.ListExternalLinks(ctx, "srv-1")
	if err != nil {
		t.Fatalf("ListExternalLinks before: %v", err)
	}
	local := LocalState{
		ExistingServers:             map[string]storage.ServerRecord{"srv-1": {ID: "srv-1", LastScannedAt: "2026-12-01T10:00:00Z"}},
		ServerScanTimes:             map[string]string{"srv-1": "2026-12-01T10:00:00Z"},
		ExistingServerLinksByServer: map[string][]storage.ExternalLinkRecord{"srv-1": linksBefore},
		Dependencies: map[string]storage.CatalogDependencyRecord{
			"object|srv-1/sales/dbo.orders|external|crm": {
				SourceKind: "object", SourceKey: "srv-1/Sales/dbo.Orders", TargetKind: "external", TargetKey: "CRM",
				Notes: "Nota local importante", Source: "human", UpdatedAt: "2026-12-01T10:00:00Z",
			},
		},
	}

	preview, parsed, err := PreviewImport(raw, "strong-passphrase", local)
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if len(preview.Warnings) == 0 || !strings.Contains(strings.ToLower(strings.Join(preview.Warnings, " ")), "link") {
		t.Fatalf("G19.1 expected warning about omitted local server links/jobs, got %+v", preview.Warnings)
	}
	if err := ApplyImport(ctx, st, preview, parsed, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport: %v", err)
	}

	// G19.1: linked server and job_step must survive.
	linksAfter, err := st.ListExternalLinks(ctx, "srv-1")
	if err != nil {
		t.Fatalf("ListExternalLinks after: %v", err)
	}
	if len(linksAfter) != 2 {
		t.Fatalf("G19.1 expected both local server links preserved, got %+v", linksAfter)
	}

	// G19.2: local metadata_json keys must survive alongside incoming bundle_key.
	dbs, err := st.ListDatabases(ctx, "srv-1")
	if err != nil || len(dbs) != 1 {
		t.Fatalf("ListDatabases: %+v err=%v", dbs, err)
	}
	var meta map[string]any
	if err := json.Unmarshal([]byte(dbs[0].MetadataJSON), &meta); err != nil {
		t.Fatalf("unmarshal merged metadata_json %q: %v", dbs[0].MetadataJSON, err)
	}
	if meta["schema_fingerprint"] != "fp-local" || meta["size_measured"] != true || meta["storage"] == nil || meta["bundle_key"] != "from-bundle" {
		t.Fatalf("G19.2 expected merged metadata_json preserving local keys + bundle_key, got %+v", meta)
	}

	// G19.3: dependency note must survive when bundle dependency has empty notes.
	dep, found, err := st.GetCatalogDependency(ctx, "object", "srv-1/Sales/dbo.Orders", "external", "CRM")
	if err != nil || !found {
		t.Fatalf("GetCatalogDependency: found=%v err=%v", found, err)
	}
	if dep.Notes != "Nota local importante" {
		t.Fatalf("G19.3 expected local dependency note preserved, got %q", dep.Notes)
	}

	// G19.1b: bundle carrying ONLY a job_step must preserve local linked_server.
	dsJobOnly := BundleDataset{
		Servers:        ds.Servers,
		Databases:      ds.Databases,
		Objects:        ds.Objects,
		ScanTimestamps: map[string]string{"srv-1": "2026-12-03T10:00:00Z"},
		Links:          []storage.ExternalLinkRecord{{ID: "job-2", SourceServerID: "srv-1", LinkType: "job_step", Name: "HourlySync", Provider: "sql_agent"}},
	}
	rawJob, err := ExportBundle(dsJobOnly, ExportOptions{ExportedBy: "bob", Passphrase: "strong-passphrase"})
	if err != nil {
		t.Fatalf("ExportBundle jobOnly: %v", err)
	}
	prev2, parsed2, err := PreviewImport(rawJob, "strong-passphrase", local)
	if err != nil {
		t.Fatalf("PreviewImport jobOnly: %v", err)
	}
	if err := ApplyImport(ctx, st, prev2, parsed2, ConflictRejectDowngrade); err != nil {
		t.Fatalf("ApplyImport jobOnly: %v", err)
	}
	linksAfter2, err := st.ListExternalLinks(ctx, "srv-1")
	if err != nil {
		t.Fatalf("ListExternalLinks after jobOnly: %v", err)
	}
	hasLinked := false
	hasJob2 := false
	for _, l := range linksAfter2 {
		if l.ID == "lnk-1" && l.LinkType == "linked_server" {
			hasLinked = true
		}
		if l.ID == "job-2" && l.LinkType == "job_step" {
			hasJob2 = true
		}
	}
	if !hasLinked || !hasJob2 {
		t.Fatalf("G19.1b expected local linked_server lnk-1 AND new job-2, got %+v", linksAfter2)
	}
}
