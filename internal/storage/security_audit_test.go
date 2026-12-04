package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

func TestSecurityAuditChainAppendAndVerify(t *testing.T) {
	ctx := context.Background()
	store, dbPath, _ := openTestStore(t)

	inputs := []SecurityAuditRecord{
		{
			EventType:    "preflight_audit",
			Severity:     "info",
			WorkspaceID:  "default",
			ActorOS:      `CORP\alice`,
			ServerID:     "srv-1",
			ServerName:   "ProdSQL-01",
			DatabaseName: "master",
			Summary:      "Pre-flight audit passed (green)",
			DetailsJSON:  `{"status":"green"}`,
		},
		{
			EventType:    "amber_override_granted",
			Severity:     "warning",
			WorkspaceID:  "ws-team-1",
			ActorOS:      `CORP\bob`,
			ServerID:     "srv-2",
			ServerName:   "ProdSQL-02",
			DatabaseName: "ERP_Prod",
			Summary:      "Temporary 24h AMBER override granted for incident CHG-101",
			DetailsJSON:  `{"mode":"24h","ticket":"CHG-101"}`,
		},
		{
			EventType:    "adhoc_query_executed",
			Severity:     "info",
			WorkspaceID:  "ws-team-1",
			ActorOS:      `CORP\bob`,
			ServerID:     "srv-1",
			ServerName:   "ProdSQL-01",
			DatabaseName: "ERP_Prod",
			Summary:      "Executed read-only SELECT on ERP_Prod",
			DetailsJSON:  `{"row_count":25,"duration_ms":14}`,
		},
	}

	saved := make([]SecurityAuditRecord, 0, len(inputs))
	for _, in := range inputs {
		rec, err := store.AppendSecurityAuditEvent(ctx, in)
		if err != nil {
			t.Fatalf("AppendSecurityAuditEvent failed: %v", err)
		}
		saved = append(saved, rec)
	}

	genesis := strings.Repeat("0", 64)
	for i, rec := range saved {
		wantSeq := int64(i + 1)
		if rec.Seq != wantSeq {
			t.Fatalf("event %d seq=%d, want %d", i, rec.Seq, wantSeq)
		}
		if len(rec.EntryHash) != 64 {
			t.Fatalf("event %d entry_hash length=%d, want 64 hex chars", i, len(rec.EntryHash))
		}
		if i == 0 && rec.PrevHash != genesis {
			t.Fatalf("event 0 prev_hash=%q, want genesis %q", rec.PrevHash, genesis)
		}
		if i > 0 && rec.PrevHash != saved[i-1].EntryHash {
			t.Fatalf("event %d prev_hash=%q, want previous entry_hash %q", i, rec.PrevHash, saved[i-1].EntryHash)
		}
	}

	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	defer rawDB.Close()

	var rawActor, rawSrvName, rawDBName, rawSummary, rawDetails string
	if err := rawDB.QueryRow(`
		SELECT actor_os, server_name, database_name, summary, details_json
		FROM security_audit_log WHERE seq = 2`).Scan(
		&rawActor, &rawSrvName, &rawDBName, &rawSummary, &rawDetails,
	); err != nil {
		t.Fatalf("query raw security_audit_log: %v", err)
	}
	for col, val := range map[string]string{
		"actor_os":      rawActor,
		"server_name":   rawSrvName,
		"database_name": rawDBName,
		"summary":       rawSummary,
		"details_json":  rawDetails,
	} {
		if !strings.HasPrefix(val, "enc:v1:") {
			t.Fatalf("expected %s to start with enc:v1:, got %q", col, val)
		}
	}
	if strings.Contains(rawSummary, "CHG-101") || strings.Contains(rawDetails, "CHG-101") || strings.Contains(rawActor, "bob") {
		t.Fatalf("raw SQLite leaked plaintext security audit values")
	}

	verification, err := store.VerifySecurityAuditChain(ctx)
	if err != nil {
		t.Fatalf("VerifySecurityAuditChain failed: %v", err)
	}
	if !verification.Valid || verification.TotalEntries != 3 || verification.FirstBrokenSeq != 0 {
		t.Fatalf("unexpected verification result: %+v", verification)
	}
}

func TestSecurityAuditChainDetectsTamperingAndDeletedRow(t *testing.T) {
	ctx := context.Background()

	seedThree := func(t *testing.T) (*Store, string) {
		t.Helper()
		store, dbPath, _ := openTestStore(t)
		for i := 1; i <= 3; i++ {
			if _, err := store.AppendSecurityAuditEvent(ctx, SecurityAuditRecord{
				EventType:    "scan_completed",
				Severity:     "info",
				WorkspaceID:  "default",
				ActorOS:      "tester",
				ServerID:     "srv-1",
				ServerName:   "SQL-1",
				DatabaseName: "AppDB",
				Summary:      fmt.Sprintf("Scan #%d completed", i),
				DetailsJSON:  fmt.Sprintf(`{"n":%d}`, i),
			}); err != nil {
				t.Fatalf("seed event %d: %v", i, err)
			}
		}
		return store, dbPath
	}

	t.Run("detects direct UPDATE tampering on summary", func(t *testing.T) {
		store, dbPath := seedThree(t)
		rawDB, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatalf("open raw sqlite: %v", err)
		}
		defer rawDB.Close()

		if _, err := rawDB.Exec(`UPDATE security_audit_log SET summary = 'tampered summary' WHERE seq = 2`); err != nil {
			t.Fatalf("tamper UPDATE failed: %v", err)
		}

		v, err := store.VerifySecurityAuditChain(ctx)
		if err != nil {
			t.Fatalf("VerifySecurityAuditChain returned error: %v", err)
		}
		if v.Valid || v.FirstBrokenSeq != 2 || v.TotalEntries != 3 {
			t.Fatalf("expected Valid=false FirstBrokenSeq=2 TotalEntries=3, got %+v", v)
		}
	})

	t.Run("detects direct UPDATE tampering on unencrypted metadata", func(t *testing.T) {
		store, dbPath := seedThree(t)
		rawDB, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatalf("open raw sqlite: %v", err)
		}
		defer rawDB.Close()

		if _, err := rawDB.Exec(`UPDATE security_audit_log SET severity = 'critical' WHERE seq = 2`); err != nil {
			t.Fatalf("tamper UPDATE severity failed: %v", err)
		}

		v, err := store.VerifySecurityAuditChain(ctx)
		if err != nil {
			t.Fatalf("VerifySecurityAuditChain returned error: %v", err)
		}
		if v.Valid || v.FirstBrokenSeq != 2 {
			t.Fatalf("expected Valid=false FirstBrokenSeq=2, got %+v", v)
		}
	})

	t.Run("detects direct DELETE of middle row seq=2", func(t *testing.T) {
		store, dbPath := seedThree(t)
		rawDB, err := sql.Open("sqlite", dbPath)
		if err != nil {
			t.Fatalf("open raw sqlite: %v", err)
		}
		defer rawDB.Close()

		if _, err := rawDB.Exec(`DELETE FROM security_audit_log WHERE seq = 2`); err != nil {
			t.Fatalf("tamper DELETE failed: %v", err)
		}

		v, err := store.VerifySecurityAuditChain(ctx)
		if err != nil {
			t.Fatalf("VerifySecurityAuditChain returned error: %v", err)
		}
		if v.Valid || v.FirstBrokenSeq != 2 || v.TotalEntries != 2 {
			t.Fatalf("expected Valid=false FirstBrokenSeq=2 TotalEntries=2, got %+v", v)
		}
	})
}

func TestSecurityAuditListPaginationAndSearch(t *testing.T) {
	ctx := context.Background()
	store, _, _ := openTestStore(t)

	events := []SecurityAuditRecord{
		{
			OccurredAt:   "2026-12-04T10:00:00Z",
			EventType:    "preflight_audit",
			Severity:     "info",
			ActorOS:      "alice",
			ServerID:     "srv-1",
			ServerName:   "CoreSQL",
			DatabaseName: "master",
			Summary:      "Audit green on CoreSQL",
			DetailsJSON:  `{"status":"green"}`,
		},
		{
			OccurredAt:   "2026-12-04T10:01:00Z",
			EventType:    "adhoc_blocked_amber",
			Severity:     "warning",
			ActorOS:      "bob",
			ServerID:     "srv-1",
			ServerName:   "CoreSQL",
			DatabaseName: "PayrollDB",
			Summary:      "Blocked ad-hoc query on PayrollDB",
			DetailsJSON:  `{"reason":"db_owner"}`,
		},
		{
			OccurredAt:   "2026-12-04T10:02:00Z",
			EventType:    "amber_override_revoked_escalation",
			Severity:     "critical",
			ActorOS:      "carol",
			ServerID:     "srv-2",
			ServerName:   "BillingPG",
			DatabaseName: "Billing",
			Summary:      "Privilege escalation detected: sysadmin",
			DetailsJSON:  `{"ticket":"INC-777"}`,
		},
		{
			OccurredAt:   "2026-12-04T10:03:00Z",
			EventType:    "adhoc_blocked_amber",
			Severity:     "warning",
			ActorOS:      "bob",
			ServerID:     "srv-2",
			ServerName:   "BillingPG",
			DatabaseName: "InvoicesDB",
			Summary:      "Blocked ad-hoc export on InvoicesDB",
			DetailsJSON:  `{"format":"csv"}`,
		},
		{
			OccurredAt:   "2026-12-04T10:04:00Z",
			EventType:    "adhoc_blocked_amber",
			Severity:     "warning",
			ActorOS:      "dave",
			ServerID:     "srv-1",
			ServerName:   "CoreSQL",
			DatabaseName: "OrdersDB",
			Summary:      "Blocked ad-hoc query on OrdersDB",
			DetailsJSON:  `{"reason":"db_datawriter"}`,
		},
	}

	for _, ev := range events {
		if _, err := store.AppendSecurityAuditEvent(ctx, ev); err != nil {
			t.Fatalf("AppendSecurityAuditEvent failed: %v", err)
		}
	}

	// Filter by ServerID + EventType + Severity.
	page1, err := store.ListSecurityAuditEvents(ctx, SecurityAuditFilter{
		ServerID:  "srv-1",
		EventType: "adhoc_blocked_amber",
		Severity:  "warning",
		Limit:     1,
		Offset:    0,
	})
	if err != nil {
		t.Fatalf("ListSecurityAuditEvents page1 failed: %v", err)
	}
	if page1.Total != 2 || len(page1.Entries) != 1 || page1.Entries[0].DatabaseName != "OrdersDB" {
		t.Fatalf("unexpected page1 result: %+v", page1)
	}

	page2, err := store.ListSecurityAuditEvents(ctx, SecurityAuditFilter{
		ServerID:  "srv-1",
		EventType: "adhoc_blocked_amber",
		Severity:  "warning",
		Limit:     1,
		Offset:    1,
	})
	if err != nil {
		t.Fatalf("ListSecurityAuditEvents page2 failed: %v", err)
	}
	if page2.Total != 2 || len(page2.Entries) != 1 || page2.Entries[0].DatabaseName != "PayrollDB" {
		t.Fatalf("unexpected page2 result: %+v", page2)
	}

	// Search over decrypted fields (case-insensitive, matching encrypted details_json / summary / server_name).
	searchRes, err := store.ListSecurityAuditEvents(ctx, SecurityAuditFilter{
		Search: "inc-777",
	})
	if err != nil {
		t.Fatalf("ListSecurityAuditEvents search failed: %v", err)
	}
	if searchRes.Total != 1 || len(searchRes.Entries) != 1 || searchRes.Entries[0].ServerID != "srv-2" || searchRes.Entries[0].Severity != "critical" {
		t.Fatalf("unexpected searchRes: %+v", searchRes)
	}

	// Search combined with pagination.
	searchPaged, err := store.ListSecurityAuditEvents(ctx, SecurityAuditFilter{
		Search: "coresql",
		Limit:  2,
		Offset: 1,
	})
	if err != nil {
		t.Fatalf("ListSecurityAuditEvents searchPaged failed: %v", err)
	}
	if searchPaged.Total != 3 || len(searchPaged.Entries) != 2 {
		t.Fatalf("expected Total=3 len=2, got %+v", searchPaged)
	}
	if searchPaged.Entries[0].DatabaseName != "PayrollDB" || searchPaged.Entries[1].DatabaseName != "master" {
		t.Fatalf("unexpected descending order in searchPaged: %+v", searchPaged.Entries)
	}

	// Verify empty chain and Limit clamping (default 50, max 200).
	emptyStore, _, _ := openTestStore(t)
	emptyVer, err := emptyStore.VerifySecurityAuditChain(ctx)
	if err != nil || !emptyVer.Valid || emptyVer.TotalEntries != 0 || emptyVer.FirstBrokenSeq != 0 {
		t.Fatalf("expected empty chain to verify as Valid=true TotalEntries=0, got %+v err=%v", emptyVer, err)
	}
	for i := 0; i < 205; i++ {
		if _, err := emptyStore.AppendSecurityAuditEvent(ctx, SecurityAuditRecord{
			EventType: "scan_started",
			Severity:  "info",
			Summary:   fmt.Sprintf("bulk-%03d", i),
		}); err != nil {
			t.Fatalf("bulk append %d: %v", i, err)
		}
	}
	defaultPage, err := emptyStore.ListSecurityAuditEvents(ctx, SecurityAuditFilter{Limit: 0})
	if err != nil || defaultPage.Total != 205 || len(defaultPage.Entries) != 50 {
		t.Fatalf("expected default Limit=50 and Total=205, got total=%d len=%d err=%v", defaultPage.Total, len(defaultPage.Entries), err)
	}
	clampedPage, err := emptyStore.ListSecurityAuditEvents(ctx, SecurityAuditFilter{Limit: 999})
	if err != nil || clampedPage.Total != 205 || len(clampedPage.Entries) != 200 {
		t.Fatalf("expected clamped Limit=200 and Total=205, got total=%d len=%d err=%v", clampedPage.Total, len(clampedPage.Entries), err)
	}
}
