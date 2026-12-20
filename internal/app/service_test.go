package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/zalando/go-keyring"
	"tejonmap/internal/ai"
	"tejonmap/internal/exporter"
	"tejonmap/internal/graph"
	"tejonmap/internal/rag"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
)

type memKeyring struct {
	mu   sync.Mutex
	data map[string]string
}

func newMemKeyring() *memKeyring {
	return &memKeyring{data: make(map[string]string)}
}

func (m *memKeyring) Set(service, user, secret string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[service+"\x00"+user] = secret
	return nil
}

func (m *memKeyring) Get(service, user string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.data[service+"\x00"+user]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (m *memKeyring) Delete(service, user string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := service + "\x00" + user
	if _, ok := m.data[k]; !ok {
		return keyring.ErrNotFound
	}
	delete(m.data, k)
	return nil
}

type xorProtector struct{ mask byte }

func (p xorProtector) Protect(plain []byte) ([]byte, error) {
	out := make([]byte, len(plain))
	for i, b := range plain {
		out[i] = b ^ p.mask
	}
	return out, nil
}

func (p xorProtector) Unprotect(cipher []byte) ([]byte, error) {
	return p.Protect(cipher)
}

type fakeScanner struct {
	mu            sync.Mutex
	engine        storage.EngineKind
	serverAudit   scanner.AuditReport
	dbAudits      map[string]scanner.AuditReport
	meta          scanner.ServerMeta
	dbSnaps       map[string]scanner.DatabaseSnapshot
	scannedDBs    []string
	metaCalls     int
	testCalls     int
	lastTestCfg   scanner.ServerConfig
	scanDelay     time.Duration
	startedDBScan chan string
	queryRes      scanner.ReadOnlyQueryResult
	queryErr      error
	queryCalls    int
	lastQuerySQL  string
	queryStarted  chan struct{}
	queryBlock    chan struct{}
	streamCols    []string
	streamRows    [][]any
	streamDelay   time.Duration
	streamStarted chan struct{}
	streamBlock   chan struct{}
}

func (f *fakeScanner) EngineType() storage.EngineKind {
	return f.engine
}

func (f *fakeScanner) TestAndAudit(ctx context.Context, cfg scanner.ServerConfig) (scanner.AuditReport, error) {
	f.mu.Lock()
	f.testCalls++
	f.lastTestCfg = cfg
	rep := f.serverAudit
	f.mu.Unlock()
	if rep.RecommendedROScript == "" {
		rep.RecommendedROScript = f.GenerateReadOnlyScript(cfg, rep)
	}
	return rep, nil
}

func (f *fakeScanner) AuditDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string) (scanner.AuditReport, error) {
	f.mu.Lock()
	rep, ok := f.dbAudits[dbName]
	f.mu.Unlock()
	if !ok {
		return scanner.AuditReport{Status: storage.AuditGreen}, nil
	}
	return rep, nil
}

func (f *fakeScanner) GenerateReadOnlyScript(cfg scanner.ServerConfig, report scanner.AuditReport) string {
	return "-- RO script for " + cfg.Name
}

func (f *fakeScanner) ListDatabases(ctx context.Context, cfg scanner.ServerConfig) ([]scanner.DatabaseInfo, error) {
	return f.meta.Databases, nil
}

func (f *fakeScanner) ScanServerMeta(ctx context.Context, cfg scanner.ServerConfig) (scanner.ServerMeta, error) {
	f.mu.Lock()
	f.metaCalls++
	f.mu.Unlock()
	return f.meta, nil
}

func (f *fakeScanner) ScanDatabase(ctx context.Context, cfg scanner.ServerConfig, dbName string) (scanner.DatabaseSnapshot, error) {
	if f.startedDBScan != nil {
		select {
		case f.startedDBScan <- dbName:
		default:
		}
	}
	if f.scanDelay > 0 {
		select {
		case <-time.After(f.scanDelay):
		case <-ctx.Done():
			return scanner.DatabaseSnapshot{}, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return scanner.DatabaseSnapshot{}, err
	}
	f.mu.Lock()
	f.scannedDBs = append(f.scannedDBs, dbName)
	snap := f.dbSnaps[dbName]
	f.mu.Unlock()
	return snap, nil
}

func (f *fakeScanner) ExecuteReadOnlyQuery(ctx context.Context, _ scanner.ServerConfig, dbName, sqlText string, maxRows int) (scanner.ReadOnlyQueryResult, error) {
	f.mu.Lock()
	f.queryCalls++
	f.lastQuerySQL = sqlText
	startedCh := f.queryStarted
	blockCh := f.queryBlock
	errRet := f.queryErr
	res := f.queryRes
	f.mu.Unlock()

	if startedCh != nil {
		select {
		case startedCh <- struct{}{}:
		default:
		}
	}
	if blockCh != nil {
		select {
		case <-ctx.Done():
			return scanner.ReadOnlyQueryResult{}, ctx.Err()
		case <-blockCh:
		}
	}
	if errRet != nil {
		return scanner.ReadOnlyQueryResult{}, errRet
	}
	if res.Database == "" {
		res.Database = dbName
	}
	if res.MaxRows == 0 {
		res.MaxRows = scanner.ClampQueryMaxRows(maxRows)
	}
	res.RowCount = len(res.Rows)
	return res, nil
}

func (f *fakeScanner) StreamReadOnlyQuery(
	ctx context.Context,
	_ scanner.ServerConfig,
	dbName string,
	sqlText string,
	onColumns func(columns []string) error,
	onRow func(row []any) error,
) (string, int64, error) {
	f.mu.Lock()
	f.queryCalls++
	f.lastQuerySQL = sqlText
	cols := f.streamCols
	rows := f.streamRows
	delay := f.streamDelay
	startedCh := f.streamStarted
	blockCh := f.streamBlock
	errRet := f.queryErr
	if len(cols) == 0 {
		cols = f.queryRes.Columns
	}
	if len(rows) == 0 {
		rows = f.queryRes.Rows
	}
	f.mu.Unlock()

	if errRet != nil {
		return dbName, 0, errRet
	}
	if onColumns != nil {
		if err := onColumns(cols); err != nil {
			return dbName, 0, err
		}
	}
	if startedCh != nil {
		select {
		case startedCh <- struct{}{}:
		default:
		}
	}
	if blockCh != nil {
		select {
		case <-ctx.Done():
			return dbName, 0, ctx.Err()
		case <-blockCh:
		}
	}
	var count int64
	for _, r := range rows {
		if delay > 0 {
			select {
			case <-ctx.Done():
				return dbName, count, ctx.Err()
			case <-time.After(delay):
			}
		} else if err := ctx.Err(); err != nil {
			return dbName, count, err
		}
		if onRow != nil {
			if err := onRow(r); err != nil {
				return dbName, count, err
			}
		}
		count++
	}
	return dbName, count, nil
}

type recordedEvent struct {
	name string
	data []any
}

type testHarness struct {
	svc    *Service
	store  *storage.Store
	vault  *secrets.Vault
	kr     *memKeyring
	reg    *scanner.Registry
	dir    string
	mu     sync.Mutex
	events []recordedEvent
}

func newTestHarness(t *testing.T, scanners ...scanner.EngineScanner) *testHarness {
	t.Helper()
	dir := t.TempDir()
	kr := newMemKeyring()
	vault, err := secrets.NewVault(filepath.Join(dir, "vault"), kr, xorProtector{mask: 0x5A})
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	store, err := storage.Open(filepath.Join(dir, "tejonmap.db"), vault)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	reg := scanner.NewRegistry()
	for _, sc := range scanners {
		reg.Register(sc)
	}

	h := &testHarness{
		store: store,
		vault: vault,
		kr:    kr,
		reg:   reg,
		dir:   dir,
	}
	svc := NewService(store, vault, reg)
	svc.setEventEmitter(func(ctx context.Context, name string, data ...any) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.events = append(h.events, recordedEvent{name: name, data: data})
	})
	h.svc = svc
	return h
}

func (h *testHarness) waitForScanDone(t *testing.T, timeout time.Duration) ScanDoneEvent {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		for _, ev := range h.events {
			if ev.name == "scan:done" && len(ev.data) > 0 {
				if done, ok := ev.data[0].(ScanDoneEvent); ok {
					h.mu.Unlock()
					return done
				}
			}
		}
		h.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for scan:done event")
	return ScanDoneEvent{}
}

func TestAmberBlocksScanWithoutOverride(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditAmber,
			EngineVersion: "16.0.1000.6",
			EngineEdition: "Enterprise Edition",
			Issues: []scanner.AuditIssue{
				{Code: "EXCESSIVE_SERVER_ROLE", Severity: "amber", Message: "sysadmin"},
			},
		},
		dbAudits: map[string]scanner.AuditReport{
			"AppDB":   {Status: storage.AuditGreen},
			"AdminDB": {Status: storage.AuditAmber},
		},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "AppDB", State: "ONLINE", Accessible: true},
				{Name: "AdminDB", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"AppDB": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-app-1", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
				},
			},
			"AdminDB": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-adm-1", SchemaName: "dbo", Name: "AuditLog", ObjectType: "table"},
				},
			},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:              "SQL-PROD",
		Engine:            storage.EngineMSSQL,
		Host:              "10.0.0.10",
		Port:              1433,
		DefaultDB:         "master",
		AuthMode:          storage.AuthSQL,
		Username:          "tejon_ro",
		Password:          "super-secret",
		TLSMode:           storage.TLSTrue,
		SavePassword:      true,
		ROOverrideAllowed: false,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if !srv.HasSavedPassword {
		t.Fatalf("expected HasSavedPassword=true")
	}

	audit, err := h.svc.TestAndAuditServer(srv.ID, "")
	if err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}
	if audit.Status != storage.AuditAmber {
		t.Fatalf("expected amber audit, got %q", audit.Status)
	}

	// Blocked when ROOverrideAllowed == false.
	_, err = h.svc.StartScan(srv.ID, "")
	if err == nil || !strings.Contains(err.Error(), "auditoría previa") {
		t.Fatalf("expected amber pre-flight audit block error, got %v", err)
	}
	if fake.metaCalls != 0 {
		t.Fatalf("expected 0 ScanServerMeta calls when blocked, got %d", fake.metaCalls)
	}

	// Scenario 2: server default_db is green, but AdminDB is amber and ROOverrideAllowed=false -> AdminDB skipped with warning in scan_runs.warnings_json.
	fake.serverAudit.Status = storage.AuditGreen
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer green: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan green server: %v", err)
	}
	done := h.waitForScanDone(t, 3*time.Second)
	if done.Status != "partial" {
		t.Fatalf("expected partial scan when AdminDB skipped, got %q (%s)", done.Status, done.ErrorMessage)
	}
	if len(fake.scannedDBs) != 1 || fake.scannedDBs[0] != "AppDB" {
		t.Fatalf("expected only AppDB scanned when AdminDB is amber without override, got %v", fake.scannedDBs)
	}
	runs, err := h.store.ListScanRuns(context.Background(), srv.ID)
	if err != nil || len(runs) == 0 {
		t.Fatalf("ListScanRuns: err=%v len=%d", err, len(runs))
	}
	if !strings.Contains(runs[0].WarningsJSON, "AdminDB") {
		t.Fatalf("expected AdminDB warning in warnings_json, got %s", runs[0].WarningsJSON)
	}

	// Scenario 3: server amber WITH GrantAmberOverride -> runs ScanServerMeta and scans both AppDB and AdminDB.
	fake.mu.Lock()
	fake.serverAudit.Status = storage.AuditAmber
	fake.scannedDBs = nil
	fake.metaCalls = 0
	fake.mu.Unlock()

	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer amber: %v", err)
	}
	// SaveServer alone cannot activate ROOverrideAllowed.
	if view, err := h.svc.SaveServer(SaveServerRequest{
		ID:                srv.ID,
		Name:              "SQL-PROD",
		Engine:            storage.EngineMSSQL,
		Host:              "10.0.0.10",
		Port:              1433,
		DefaultDB:         "master",
		AuthMode:          storage.AuthSQL,
		Username:          "tejon_ro",
		TLSMode:           storage.TLSTrue,
		SavePassword:      true,
		ROOverrideAllowed: true,
	}); err != nil || view.ROOverrideAllowed {
		t.Fatalf("SaveServer must not enable ROOverrideAllowed directly: view=%+v err=%v", view, err)
	}
	if granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      "SQL-PROD",
		DurationMode:           "24h",
		Reason:                 "Approved catalog scan across AppDB and AdminDB",
		ResponsibilityAccepted: true,
	}); err != nil || !granted.ROOverrideAllowed {
		t.Fatalf("GrantAmberOverride: view=%+v err=%v", granted, err)
	}
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()

	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan with override: %v", err)
	}
	done = h.waitForScanDone(t, 3*time.Second)
	if done.Status != "completed" {
		t.Fatalf("expected completed scan with override, got %q", done.Status)
	}
	if fake.metaCalls != 1 {
		t.Fatalf("expected 1 ScanServerMeta call, got %d", fake.metaCalls)
	}
	if len(fake.scannedDBs) != 2 {
		t.Fatalf("expected both AppDB and AdminDB scanned with override, got %v", fake.scannedDBs)
	}
}

func TestScanCancellationOfflineSearchAndAnnotationsSurviveRescan(t *testing.T) {
	startedCh := make(chan string, 4)
	fake := &fakeScanner{
		engine:        storage.EnginePostgres,
		serverAudit:   scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.2"},
		startedDBScan: startedCh,
		scanDelay:     250 * time.Millisecond,
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "billing", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"billing": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-inv", SchemaName: "public", Name: "invoices", ObjectType: "table", Description: "Customer invoices"},
					{ID: "obj-cust", SchemaName: "public", Name: "customers", ObjectType: "table"},
				},
				Columns: []storage.ColumnRecord{
					{ID: "col-inv-id", ObjectID: "obj-inv", OrdinalPos: 1, Name: "id", DataType: "bigint", IsPK: true},
					{ID: "col-inv-cid", ObjectID: "obj-inv", OrdinalPos: 2, Name: "customer_id", DataType: "bigint"},
					{ID: "col-cust-id", ObjectID: "obj-cust", OrdinalPos: 1, Name: "id", DataType: "bigint", IsPK: true},
				},
				ForeignKeys: []storage.ForeignKeyRecord{
					{ID: "fk-1", ConstraintName: "fk_inv_cust", SrcObjectID: "obj-inv", SrcColumn: "customer_id", DstObjectID: "obj-cust", DstColumn: "id"},
				},
				Routines: []storage.RoutineRecord{
					{
						ID:          "rt-recalc",
						SchemaName:  "public",
						Name:        "sp_recalc_invoice",
						RoutineType: "function",
						Definition:  "BEGIN UPDATE public.invoices SET status = 'RECONCILED_XYZZY' WHERE total > 0; END;",
					},
				},
			},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "PG-BILLING",
		Engine:       storage.EnginePostgres,
		Host:         "10.0.0.20",
		Port:         5432,
		DefaultDB:    "postgres",
		AuthMode:     storage.AuthPGPassword,
		Username:     "tejon_ro",
		Password:     "pg-secret",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}

	// 1. Test CancelScan aborts an in-flight scan cleanly.
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for ScanDatabase to start")
	}
	if err := h.svc.CancelScan(srv.ID); err != nil {
		t.Fatalf("CancelScan: %v", err)
	}
	done := h.waitForScanDone(t, 3*time.Second)
	if done.Status != "cancelled" {
		t.Fatalf("expected cancelled status, got %q", done.Status)
	}

	// 2. Run a full scan without delay, add annotation, verify SearchCatalog, then re-scan and verify annotation survives.
	fake.scanDelay = 0
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan full: %v", err)
	}
	done = h.waitForScanDone(t, 3*time.Second)
	if done.Status != "completed" {
		t.Fatalf("expected completed status, got %q (%s)", done.Status, done.ErrorMessage)
	}

	ann, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "column",
		TargetKey:  "public.invoices.status",
		Notes:      "Derived from fiscal reconciliation MAGIC_NOTE_TOKEN",
		Source:     "human",
	})
	if err != nil {
		t.Fatalf("UpsertAnnotation: %v", err)
	}
	if ann.Revision != 1 {
		t.Fatalf("expected revision 1, got %d", ann.Revision)
	}

	// Verify SearchCatalog finds encrypted routine definition and encrypted annotation notes.
	resRoutine, err := h.svc.SearchCatalog("RECONCILED_XYZZY")
	if err != nil {
		t.Fatalf("SearchCatalog routine: %v", err)
	}
	if len(resRoutine.Routines) != 1 || resRoutine.Routines[0].ID != "rt-recalc" {
		t.Fatalf("expected rt-recalc hit in SearchCatalog, got %+v", resRoutine.Routines)
	}

	resAnn, err := h.svc.SearchCatalog("MAGIC_NOTE_TOKEN")
	if err != nil {
		t.Fatalf("SearchCatalog annotation: %v", err)
	}
	if len(resAnn.Annotations) != 1 || resAnn.Annotations[0].ID != ann.ID {
		t.Fatalf("expected annotation hit in SearchCatalog, got %+v", resAnn.Annotations)
	}

	// Re-scan the same DB and verify annotation survives intact.
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan rescan: %v", err)
	}
	done = h.waitForScanDone(t, 3*time.Second)
	if done.Status != "completed" {
		t.Fatalf("expected completed on rescan, got %q", done.Status)
	}

	annsAfter, err := h.svc.ListAnnotations("column", "public.invoices")
	if err != nil || len(annsAfter) != 1 {
		t.Fatalf("expected annotation to survive rescan, err=%v len=%d", err, len(annsAfter))
	}
	if annsAfter[0].Notes != ann.Notes {
		t.Fatalf("annotation notes changed after rescan: %q", annsAfter[0].Notes)
	}

	// Verify graph, explorer, and context helpers work end-to-end on scanned data.
	g1, err := h.svc.GetGraph(1, "", nil, graph.GraphFilter{})
	if err != nil || len(g1.Nodes) != 1 {
		t.Fatalf("GetGraph(1): err=%v nodes=%d", err, len(g1.Nodes))
	}
	expanded, err := h.svc.ExpandOneHopFK([]string{"obj-inv"})
	if err != nil || len(expanded) != 2 {
		t.Fatalf("ExpandOneHopFK: err=%v expanded=%v", err, expanded)
	}
	refRts, err := h.svc.ExpandReferencingRoutines([]string{"obj-inv"})
	if err != nil || len(refRts) != 1 || refRts[0] != "rt-recalc" {
		t.Fatalf("ExpandReferencingRoutines: err=%v refRts=%v", err, refRts)
	}
}

func TestBundleAndAnnotationsServiceFlow(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "Sales", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"Sales": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-sales-1", SchemaName: "dbo", Name: "FactSales", ObjectType: "table"},
				},
				Columns: []storage.ColumnRecord{
					{ID: "col-sales-1", ObjectID: "obj-sales-1", OrdinalPos: 1, Name: "Total", DataType: "decimal(18,2)"},
				},
			},
		},
	}
	h1 := newTestHarness(t, fake)
	h2 := newTestHarness(t, fake)

	// Test startup status & disclaimer & passphrase lock.
	st, err := h1.svc.GetAppStatus()
	if err != nil || st.DisclaimerAccepted || !st.VaultUnlocked {
		t.Fatalf("unexpected initial AppStatus: %+v err=%v", st, err)
	}
	if err := h1.svc.AcceptDisclaimer(); err != nil {
		t.Fatalf("AcceptDisclaimer: %v", err)
	}
	st, err = h1.svc.GetAppStatus()
	if err != nil || !st.DisclaimerAccepted || st.DisclaimerAcceptedAt == "" {
		t.Fatalf("expected DisclaimerAccepted=true, got %+v err=%v", st, err)
	}

	srv, err := h1.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-SALES",
		Engine:       storage.EngineMSSQL,
		Host:         "192.168.10.5",
		Port:         1433,
		DefaultDB:    "Sales",
		AuthMode:     storage.AuthSQL,
		Username:     "ro_user",
		Password:     "pwd123",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h1.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}
	if _, err := h1.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	if done := h1.waitForScanDone(t, 3*time.Second); done.Status != "completed" {
		t.Fatalf("expected completed scan, got %q", done.Status)
	}

	// Import AI annotation drafts from JSON -> saved as ai_draft.
	drafts, err := h1.svc.ImportAnnotationDraftsJSON("```json\n" + fmt.Sprintf(`[{"target_kind":"column","target_key":"%s/Sales/dbo.FactSales.Total","notes":"Net invoiced amount"}]`, srv.ID) + "\n```")
	if err != nil {
		t.Fatalf("ImportAnnotationDraftsJSON: %v", err)
	}
	if len(drafts) != 1 || drafts[0].Source != "ai_draft" {
		t.Fatalf("expected 1 ai_draft annotation, got %+v", drafts)
	}

	// Export AI context to file and test AI inference endpoint.
	ctxOut := filepath.Join(h1.dir, "ctx.md")
	savedPath, err := h1.svc.saveAIContextFileToPath(exporter.ExportRequest{
		ObjectIDs:   []string{"obj-sales-1"},
		Format:      exporter.FormatMarkdown,
		RedactHosts: true,
	}, ctxOut)
	if err != nil || savedPath != ctxOut {
		t.Fatalf("saveAIContextFileToPath: err=%v path=%q", err, savedPath)
	}
	if rawCtx, err := os.ReadFile(ctxOut); err != nil || !strings.Contains(string(rawCtx), "[borrador IA]") {
		t.Fatalf("expected exported context to include [borrador IA], err=%v", err)
	}

	// Test optional BYOK AI inference with injected AIInferFunc (verifies Vault API key retrieval + ai_draft persistence).
	var gotAPIKey string
	var gotModel string
	h1.svc.setAIInferFunc(func(ctx context.Context, cfg ai.ProviderConfig, apiKey string, contextPayload string) ([]ai.AnnotationDraft, error) {
		gotAPIKey = apiKey
		gotModel = cfg.Model
		return []ai.AnnotationDraft{
			{TargetKind: "object", TargetKey: srv.ID + "/Sales/dbo.FactSales", Notes: "Core sales ledger"},
		}, nil
	})

	if err := h1.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "test-openai",
		BaseURL:    "https://api.example.invalid/v1",
		Model:      "gpt-test",
	}, "sk-secret-key"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}
	aiCfg, err := h1.svc.GetAIConfig()
	if err != nil || !aiCfg.HasAPIKey || !aiCfg.Enabled {
		t.Fatalf("GetAIConfig: %+v err=%v", aiCfg, err)
	}
	inferred, err := h1.svc.InferDescriptionsWithAI(exporter.ExportRequest{ObjectIDs: []string{"obj-sales-1"}})
	if err != nil || len(inferred) != 1 || inferred[0].Source != "ai_draft" {
		t.Fatalf("InferDescriptionsWithAI: err=%v inferred=%+v", err, inferred)
	}
	if gotAPIKey != "sk-secret-key" || gotModel != "gpt-test" {
		t.Fatalf("unexpected AI provider arguments: key=%q model=%q", gotAPIKey, gotModel)
	}

	// Export .tejonmap package, preview on second instance (ready_to_merge), import, then preview again (no_changes).
	bundlePath := filepath.Join(h1.dir, "team.tejonmap")
	exportedPath, err := h1.svc.exportTeamBundleToPath(ExportBundleRequest{
		ExportedBy:     "alice",
		Passphrase:     "team-pass",
		AnonymizeHosts: true,
	}, bundlePath)
	if err != nil || exportedPath != bundlePath {
		t.Fatalf("exportTeamBundleToPath: err=%v path=%q", err, exportedPath)
	}

	preview, err := h2.svc.previewTeamBundleFromPath(bundlePath, PreviewBundleRequest{Passphrase: "team-pass"})
	if err != nil {
		t.Fatalf("previewTeamBundleFromPath: %v", err)
	}
	if preview.Status != "ready_to_merge" {
		t.Fatalf("expected ready_to_merge, got %q (%s)", preview.Status, preview.BlockedReason)
	}

	// Reject mismatched preview SHA-256 before writing anything.
	if _, err := h2.svc.importTeamBundleFromPath(bundlePath, ImportTeamBundleRequest{
		Passphrase:     "team-pass",
		ImportMode:     "merge",
		Policy:         "reject_downgrade",
		ExpectedSHA256: "deadbeef",
	}); err == nil {
		t.Fatal("expected importTeamBundleFromPath to reject mismatched expectedSHA256")
	}

	importedRes, err := h2.svc.importTeamBundleFromPath(bundlePath, ImportTeamBundleRequest{
		Passphrase:     "team-pass",
		ImportMode:     "merge",
		Policy:         "reject_downgrade",
		ExpectedSHA256: preview.ContentSHA256,
	})
	if err != nil {
		t.Fatalf("importTeamBundleFromPath: %v", err)
	}
	if importedRes.Preview.Status != "ready_to_merge" {
		t.Fatalf("expected ready_to_merge from importTeamBundleFromPath, got %q", importedRes.Preview.Status)
	}

	preview2, err := h2.svc.previewTeamBundleFromPath(bundlePath, PreviewBundleRequest{Passphrase: "team-pass"})
	if err != nil {
		t.Fatalf("PreviewTeamBundle 2: %v", err)
	}
	if preview2.Status != "no_changes" {
		t.Fatalf("expected no_changes on repeat preview, got %q", preview2.Status)
	}

	h2Anns, err := h2.svc.ListAnnotations("", "")
	if err != nil || len(h2Anns) != 2 {
		t.Fatalf("expected 2 annotations imported into h2, err=%v len=%d", err, len(h2Anns))
	}
}

func TestExplorerPermissionsGraphAndVaultLock(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0"},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "CoreDB", State: "ONLINE", Accessible: true},
			},
			Principals: []storage.PrincipalRecord{
				{ID: "p-alice", Name: "alice", PrincipalType: "SQL_LOGIN"},
				{ID: "p-role-ro", Name: "db_reader", PrincipalType: "SERVER_ROLE"},
			},
			Memberships: []storage.MembershipRecord{
				{ID: "m-1", MemberPrincipalID: "p-alice", RolePrincipalID: "p-role-ro"},
			},
			Permissions: []storage.PermissionRecord{
				{ID: "perm-1", PrincipalID: "p-role-ro", ScopeType: "OBJECT_OR_COLUMN", ObjectName: "dbo.Customers", PermissionName: "SELECT", State: "GRANT"},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"CoreDB": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-cust", SchemaName: "dbo", Name: "Customers", ObjectType: "table"},
					{ID: "obj-ord", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
				},
				Columns: []storage.ColumnRecord{
					{ID: "col-c1", ObjectID: "obj-cust", OrdinalPos: 1, Name: "Id", DataType: "int", IsPK: true},
					{ID: "col-o1", ObjectID: "obj-ord", OrdinalPos: 1, Name: "CustomerId", DataType: "int"},
				},
				ForeignKeys: []storage.ForeignKeyRecord{
					{ID: "fk-o-c", ConstraintName: "FK_Orders_Customers", SrcObjectID: "obj-ord", SrcColumn: "CustomerId", DstObjectID: "obj-cust", DstColumn: "Id"},
				},
				Routines: []storage.RoutineRecord{
					{ID: "rt-upd", SchemaName: "dbo", Name: "sp_TouchCustomer", RoutineType: "procedure", Definition: "UPDATE dbo.Customers SET Name = 'X';"},
				},
			},
		},
	}
	h := newTestHarness(t, fake)

	// Vault passphrase lock/unlock roundtrip.
	if err := h.svc.SetMasterPassphrase("master-pass-123"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	h.vault.Lock()
	if _, err := h.svc.ListServers(); err == nil {
		t.Fatalf("expected error while vault is locked")
	}
	if err := h.svc.UnlockVault("wrong"); err == nil {
		t.Fatalf("expected error on wrong passphrase")
	}
	if err := h.svc.UnlockVault("master-pass-123"); err != nil {
		t.Fatalf("UnlockVault: %v", err)
	}

	srv1, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-1", Engine: storage.EngineMSSQL, Host: "10.1.1.1", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer 1: %v", err)
	}
	srv2, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SRV-2", Engine: storage.EngineMSSQL, Host: "10.1.1.2", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer 2: %v", err)
	}

	script, err := h.svc.GetReadOnlyScript(srv1.ID)
	if err != nil || !strings.Contains(script, "SRV-1") {
		t.Fatalf("GetReadOnlyScript: err=%v script=%q", err, script)
	}

	if _, err := h.svc.StartScan(srv1.ID, "ephemeral-pw"); err != nil {
		t.Fatalf("StartScan (auto-audit): %v", err)
	}
	if done := h.waitForScanDone(t, 3*time.Second); done.Status != "completed" {
		t.Fatalf("expected completed scan, got %q", done.Status)
	}

	dbs, err := h.store.ListDatabases(context.Background(), srv1.ID)
	if err != nil || len(dbs) != 1 {
		t.Fatalf("ListDatabases: err=%v len=%d", err, len(dbs))
	}
	dbID := dbs[0].ID

	// Explorer & permissions queries.
	objDetail, err := h.svc.GetObjectDetail("obj-cust")
	if err != nil || len(objDetail.Columns) != 1 || len(objDetail.ForeignKeys) != 1 {
		t.Fatalf("GetObjectDetail: err=%v detail=%+v", err, objDetail)
	}
	rtDetail, err := h.svc.GetRoutineDetail("rt-upd")
	if err != nil || !strings.Contains(rtDetail.Definition, "UPDATE dbo.Customers") {
		t.Fatalf("GetRoutineDetail: err=%v rt=%+v", err, rtDetail)
	}
	hits, err := h.svc.FindReferencingRoutines(dbID, "dbo.Customers", "")
	if err != nil || len(hits) != 1 || hits[0].AccessKind != "WRITE" {
		t.Fatalf("FindReferencingRoutines: err=%v hits=%+v", err, hits)
	}

	prinAccess, err := h.svc.QueryPrincipalAccess("p-alice")
	if err != nil || len(prinAccess.InheritedRoles) != 1 || len(prinAccess.Permissions) != 1 {
		t.Fatalf("QueryPrincipalAccess: err=%v access=%+v", err, prinAccess)
	}
	targetAccess, err := h.svc.QueryTargetAccess(srv1.ID, "CoreDB", "dbo.Customers")
	if err != nil || len(targetAccess.Entries) < 2 {
		t.Fatalf("QueryTargetAccess: err=%v entries=%+v", err, targetAccess.Entries)
	}

	// Manual links + Graphs L1/L2/L3.
	ml, err := h.svc.BindManualLink(BindManualLinkRequest{
		SourceServerID: srv1.ID, TargetServerID: srv2.ID, Label: "ETL Link",
	})
	if err != nil {
		t.Fatalf("BindManualLink: %v", err)
	}
	g1, err := h.svc.GetGraph(1, "", nil, graph.GraphFilter{})
	if err != nil || len(g1.Edges) != 1 {
		t.Fatalf("GetGraph(1): err=%v edges=%d", err, len(g1.Edges))
	}
	g2, err := h.svc.GetGraph(2, dbID, nil, graph.GraphFilter{})
	if err != nil || len(g2.Nodes) == 0 {
		t.Fatalf("GetGraph(2): err=%v nodes=%d", err, len(g2.Nodes))
	}
	g3Empty, err := h.svc.GetGraph(3, dbID, nil, graph.GraphFilter{})
	if err != nil || len(g3Empty.Nodes) != 0 || len(g3Empty.Edges) != 0 {
		t.Fatalf("GetGraph(3, empty): err=%v nodes=%d edges=%d", err, len(g3Empty.Nodes), len(g3Empty.Edges))
	}
	g3, err := h.svc.GetGraph(3, dbID, []string{"obj-ord"}, graph.GraphFilter{})
	if err != nil || len(g3.Nodes) != 2 || len(g3.Edges) != 1 {
		t.Fatalf("GetGraph(3): err=%v nodes=%d edges=%d", err, len(g3.Nodes), len(g3.Edges))
	}
	cat, err := h.svc.ListDatabaseCatalog(dbID)
	if err != nil || len(cat.ForeignKeys) != 1 {
		t.Fatalf("ListDatabaseCatalog(fk): err=%v fks=%d", err, len(cat.ForeignKeys))
	}
	if err := h.svc.DeleteManualLink(ml.ID); err != nil {
		t.Fatalf("DeleteManualLink: %v", err)
	}

	// Presets & manual prompt & DeleteServer.
	preset, err := h.svc.SavePreset(storage.ContextPresetRecord{
		Name: "Sales Core", SelectionJSON: `{"object_ids":["obj-cust"]}`, Format: "markdown",
	})
	if err != nil {
		t.Fatalf("SavePreset: %v", err)
	}
	presets, err := h.svc.ListPresets()
	if err != nil || len(presets) != 1 {
		t.Fatalf("ListPresets: err=%v len=%d", err, len(presets))
	}
	prompt, err := h.svc.BuildManualInferencePrompt(exporter.ExportRequest{ObjectIDs: []string{"obj-cust"}})
	if err != nil || !strings.Contains(prompt, "Customers") {
		t.Fatalf("BuildManualInferencePrompt: err=%v", err)
	}
	if err := h.svc.DeletePreset(preset.ID); err != nil {
		t.Fatalf("DeletePreset: %v", err)
	}
	if err := h.svc.DeleteServer(srv2.ID); err != nil {
		t.Fatalf("DeleteServer: %v", err)
	}

	// Test SaveAIContextFile using injected SaveDialog.
	dialogOut := filepath.Join(h.dir, "dialog-ctx.md")
	h.svc.setSaveDialog(func(ctx context.Context, opts runtime.SaveDialogOptions) (string, error) {
		return dialogOut, nil
	})
	chosenPath, err := h.svc.SaveAIContextFile(exporter.ExportRequest{ObjectIDs: []string{"obj-cust"}})
	if err != nil || chosenPath != dialogOut {
		t.Fatalf("SaveAIContextFile via dialog: err=%v path=%q", err, chosenPath)
	}
	if _, err := os.Stat(dialogOut); err != nil {
		t.Fatalf("expected dialog output file to exist: %v", err)
	}
}

func TestQueryTargetAccessRules(t *testing.T) {
	h := newTestHarness(t)
	ctx := context.Background()

	seed := func(srv storage.ServerRecord, meta storage.ServerMetaSnapshot, snaps map[string]storage.DatabaseSnapshot) {
		t.Helper()
		if err := h.store.UpsertServer(ctx, srv); err != nil {
			t.Fatalf("UpsertServer %s: %v", srv.ID, err)
		}
		if err := h.store.ReplaceServerMeta(ctx, srv.ID, meta); err != nil {
			t.Fatalf("ReplaceServerMeta %s: %v", srv.ID, err)
		}
		for dbID, snap := range snaps {
			if err := h.store.ReplaceDatabaseSnapshot(ctx, dbID, snap); err != nil {
				t.Fatalf("ReplaceDatabaseSnapshot %s: %v", dbID, err)
			}
		}
	}
	prin := func(id, srvID, name, typ string, super bool) storage.PrincipalRecord {
		return storage.PrincipalRecord{ID: id, ServerID: srvID, Name: name, PrincipalType: typ, IsSuperuserOrSysadmin: super}
	}
	perm := func(id, srvID, holder, scope, object, name, state string) storage.PermissionRecord {
		return storage.PermissionRecord{ID: id, ServerID: srvID, PrincipalID: holder, ScopeType: scope, ObjectName: object, PermissionName: name, State: state}
	}
	member := func(srvID, memberID, roleID string) storage.MembershipRecord {
		return storage.MembershipRecord{ID: "m-" + memberID + "-" + roleID, ServerID: srvID, MemberPrincipalID: memberID, RolePrincipalID: roleID}
	}

	const ms = "srv-ms"
	seed(
		storage.ServerRecord{ID: ms, Name: "SQL-ACC", Engine: storage.EngineMSSQL, Host: "10.0.0.30", Port: 1433, AuthMode: storage.AuthSQL, Username: "tejonmap_ro"},
		storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{
				{ID: "db-sales", ServerID: ms, Name: "Sales", State: "ONLINE", Accessible: true},
				{ID: "db-other", ServerID: ms, Name: "Other", State: "ONLINE", Accessible: true},
			},
			Principals: []storage.PrincipalRecord{
				func() storage.PrincipalRecord { p := prin("l-alice", ms, "alice", "SQL_LOGIN", false); p.MetadataJSON = `{"sid":"0xA1"}`; return p }(),
				func() storage.PrincipalRecord { p := prin("l-bob", ms, "bob", "SQL_LOGIN", false); p.MetadataJSON = `{"sid":"0xB1"}`; return p }(),
				func() storage.PrincipalRecord { p := prin("l-dave", ms, "dave", "SQL_LOGIN", false); p.MetadataJSON = `{"sid":"0xD1"}`; return p }(),
				func() storage.PrincipalRecord { p := prin("l-sa", ms, "sa", "SQL_LOGIN", true); p.MetadataJSON = `{"sid":"0x01"}`; return p }(),
				prin("r-sysadmin", ms, "sysadmin", "SERVER_ROLE", false),
			},
			Memberships: []storage.MembershipRecord{member(ms, "l-sa", "r-sysadmin")},
			Permissions: []storage.PermissionRecord{
				perm("sp-control", ms, "l-dave", "SERVER", "", "CONTROL SERVER", "GRANT"),
				perm("sp-connect", ms, "l-alice", "SERVER", "", "CONNECT SQL", "GRANT"),
			},
		},
		map[string]storage.DatabaseSnapshot{
			"db-sales": {
				Objects:  []storage.DBObjectRecord{{ID: "o-orders", SchemaName: "dbo", Name: "Orders", ObjectType: "table"}},
				Routines: []storage.RoutineRecord{{ID: "rt-create", SchemaName: "dbo", Name: "sp_CreateOrder", RoutineType: "PROCEDURE"}},
				Principals: []storage.PrincipalRecord{
					func() storage.PrincipalRecord { p := prin("u-alice", ms, "alice", "SQL_USER", false); p.MetadataJSON = `{"sid":"0xA1"}`; return p }(),
					func() storage.PrincipalRecord { p := prin("u-bob", ms, "bob", "SQL_USER", false); p.MetadataJSON = `{"sid":"0xB1"}`; return p }(),
					prin("u-carol", ms, "carol", "SQL_USER", false),
					prin("u-erin", ms, "erin", "SQL_USER", false),
					prin("u-dbo", ms, "dbo", "SQL_USER", true),
					prin("dr-ventas", ms, "rol_ventas", "DATABASE_ROLE", false),
					prin("dr-reader", ms, "db_datareader", "DATABASE_ROLE", false),
					prin("dr-owner", ms, "db_owner", "DATABASE_ROLE", true),
					prin("dr-secadmin", ms, "db_securityadmin", "DATABASE_ROLE", false),
				},
				Memberships: []storage.MembershipRecord{
					member(ms, "u-bob", "dr-ventas"),
					member(ms, "u-carol", "dr-reader"),
					member(ms, "u-erin", "dr-secadmin"),
				},
				Permissions: []storage.PermissionRecord{
					perm("p-obj", ms, "dr-ventas", "OBJECT_OR_COLUMN", "dbo.Orders", "SELECT", "GRANT"),
					perm("p-deny", ms, "u-bob", "OBJECT_OR_COLUMN", "dbo.Orders", "DELETE", "DENY"),
					perm("p-schema", ms, "u-alice", "SCHEMA", "dbo", "SELECT", "GRANT"),
					perm("p-schema-exec", ms, "u-alice", "SCHEMA", "dbo", "EXECUTE", "GRANT"),
					perm("p-schema-rep", ms, "u-erin", "SCHEMA", "rep", "SELECT", "GRANT"),
					perm("p-db-select", ms, "u-erin", "DATABASE", "", "SELECT", "GRANT"),
					perm("p-db-connect", ms, "u-erin", "DATABASE", "", "CONNECT", "GRANT"),
					perm("p-type", ms, "u-erin", "TYPE", "Orders", "REFERENCES", "GRANT"),
					perm("p-rt", ms, "dr-ventas", "OBJECT_OR_COLUMN", "dbo.sp_CreateOrder", "EXECUTE", "GRANT"),
				},
			},
			"db-other": {
				Principals:  []storage.PrincipalRecord{prin("u-frank", ms, "frank", "SQL_USER", false)},
				Permissions: []storage.PermissionRecord{perm("p-other", ms, "u-frank", "OBJECT_OR_COLUMN", "dbo.Orders", "SELECT", "GRANT")},
			},
		},
	)

	// PostgreSQL stores each role once per database and once at server level; memberships only link the latter.
	const pg = "srv-pg"
	seed(
		storage.ServerRecord{ID: pg, Name: "PG-ACC", Engine: storage.EnginePostgres, Host: "10.0.0.31", Port: 5432, AuthMode: storage.AuthSQL, Username: "tejonmap_ro"},
		storage.ServerMetaSnapshot{
			Databases: []storage.DatabaseRecord{{ID: "db-app", ServerID: pg, Name: "app", State: "ONLINE", Accessible: true}},
			Principals: []storage.PrincipalRecord{
				prin("s-postgres", pg, "postgres", "LOGIN_ROLE", true),
				prin("s-app-ro", pg, "app_ro", "GROUP_ROLE", false),
				prin("s-ana", pg, "ana", "LOGIN_ROLE", false),
				prin("s-luis", pg, "luis", "LOGIN_ROLE", false),
				prin("s-readall", pg, "pg_read_all_data", "GROUP_ROLE", false),
			},
			Memberships: []storage.MembershipRecord{member(pg, "s-ana", "s-app-ro"), member(pg, "s-luis", "s-readall")},
			Permissions: []storage.PermissionRecord{perm("pg-connect", pg, "s-ana", "DATABASE", "app", "CONNECT", "GRANT")},
		},
		map[string]storage.DatabaseSnapshot{
			"db-app": {
				Objects:  []storage.DBObjectRecord{{ID: "o-pg-orders", SchemaName: "public", Name: "orders", ObjectType: "table"}},
				Routines: []storage.RoutineRecord{{ID: "rt-total", SchemaName: "public", Name: "fn_total", RoutineType: "FUNCTION"}},
				Principals: []storage.PrincipalRecord{
					prin("d-postgres", pg, "postgres", "LOGIN_ROLE", true),
					prin("d-app-ro", pg, "app_ro", "GROUP_ROLE", false),
					prin("d-readall", pg, "pg_read_all_data", "GROUP_ROLE", false),
					prin("d-public", pg, "PUBLIC", "PSEUDO_ROLE", false),
				},
				Permissions: []storage.PermissionRecord{
					perm("pg-tbl", pg, "d-app-ro", "TABLE", "public.orders", "SELECT", "GRANT"),
					perm("pg-rt", pg, "d-public", "ROUTINE", "public.fn_total", "EXECUTE", "GRANT"),
				},
			},
		},
	)

	// Entry keys: principalID|STATE PERMISSION|scope|viaRole, plus "|linked" for a login listed through its database user.
	cases := []struct {
		name, server, db, object, kind string
		has, lacks                     []string
	}{
		{"object grant", ms, "Sales", "dbo.Orders", "object", []string{"dr-ventas|GRANT SELECT|object|"}, []string{"u-frank"}},
		{"role member expansion and login link", ms, "Sales", "dbo.Orders", "object",
			[]string{"u-bob|GRANT SELECT|object|rol_ventas", "l-bob|GRANT SELECT|object|rol_ventas|linked"}, nil},
		{"schema grant", ms, "Sales", "dbo.Orders", "object",
			[]string{"u-alice|GRANT SELECT|schema|", "l-alice|GRANT SELECT|schema||linked"}, []string{"EXECUTE", "u-erin|GRANT SELECT|schema|"}},
		{"database-scope SELECT", ms, "Sales", "dbo.Orders", "object", []string{"u-erin|GRANT SELECT|database|"}, nil},
		{"CONNECT and foreign classes excluded", ms, "Sales", "dbo.Orders", "object", nil, []string{"CONNECT", "REFERENCES"}},
		{"DENY", ms, "Sales", "dbo.Orders", "object", []string{"u-bob|DENY DELETE|object|", "l-bob|DENY DELETE|object||linked"}, nil},
		{"implicit fixed roles", ms, "Sales", "dbo.Orders", "object",
			[]string{
				"dr-reader|GRANT SELECT|implicit_role|", "u-carol|GRANT SELECT|implicit_role|db_datareader",
				"dr-owner|GRANT CONTROL|implicit_role|", "u-dbo|GRANT CONTROL|implicit_role|db_owner",
				"r-sysadmin|GRANT CONTROL|implicit_role|", "l-sa|GRANT CONTROL|implicit_role|sysadmin",
				"l-dave|GRANT CONTROL SERVER|server|",
			},
			[]string{"dr-secadmin"}},
		{"routine target", ms, "Sales", "dbo.sp_CreateOrder", "routine",
			[]string{
				"dr-ventas|GRANT EXECUTE|object|", "u-bob|GRANT EXECUTE|object|rol_ventas",
				"u-alice|GRANT EXECUTE|schema|", "dr-owner|GRANT CONTROL|implicit_role|",
			},
			[]string{"SELECT", "DELETE", "u-carol", "u-erin"}},
		{"postgres table", pg, "app", "public.orders", "object",
			[]string{
				"s-app-ro|GRANT SELECT|object|", "s-ana|GRANT SELECT|object|app_ro",
				"s-postgres|GRANT ALL|superuser|",
				"s-readall|GRANT SELECT|implicit_role|", "s-luis|GRANT SELECT|implicit_role|pg_read_all_data",
			},
			[]string{"CONNECT", "EXECUTE", "d-app-ro", "d-postgres", "d-readall"}},
		{"postgres routine", pg, "app", "public.fn_total", "routine",
			[]string{"d-public|GRANT EXECUTE|object|", "s-postgres|GRANT ALL|superuser|"}, []string{"SELECT", "s-ana"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view, err := h.svc.QueryTargetAccess(tc.server, tc.db, tc.object)
			if err != nil {
				t.Fatalf("QueryTargetAccess: %v", err)
			}
			if view.ObjectKind != tc.kind {
				t.Fatalf("object kind = %q, want %q", view.ObjectKind, tc.kind)
			}
			keys := make([]string, 0, len(view.Entries))
			for _, e := range view.Entries {
				k := e.Principal.ID + "|" + e.Permission.State + " " + e.Permission.PermissionName + "|" + e.Scope + "|" + e.ViaRole
				if e.LinkedByName {
					k += "|linked"
				}
				keys = append(keys, k)
			}
			all := "\n" + strings.Join(keys, "\n") + "\n"
			for _, want := range tc.has {
				if !strings.Contains(all, "\n"+want+"\n") {
					t.Errorf("missing %q in:%s", want, all)
				}
			}
			for _, bad := range tc.lacks {
				if strings.Contains(all, bad) {
					t.Errorf("unexpected %q in:%s", bad, all)
				}
			}
		})
	}

	// The role tables of both directions must not drift apart.
	for _, name := range []string{"sysadmin", "db_owner"} {
		if _, ok := implicitRoleGrants[name]; !ok {
			t.Errorf("admin role %q missing from implicitRoleGrants", name)
		}
	}
	for name := range readRoleNames {
		if _, ok := implicitRoleGrants[name]; !ok {
			t.Errorf("read role %q missing from implicitRoleGrants", name)
		}
	}
}

func TestScanThrottleAboveThirtyDBs(t *testing.T) {
	dbs := make([]scanner.DatabaseInfo, 0, 32)
	snaps := make(map[string]scanner.DatabaseSnapshot, 32)
	for i := 1; i <= 32; i++ {
		name := fmt.Sprintf("DB_%02d", i)
		dbs = append(dbs, scanner.DatabaseInfo{Name: name, State: "ONLINE", Accessible: true})
		snaps[name] = scanner.DatabaseSnapshot{}
	}
	fake := &fakeScanner{
		engine:      storage.EnginePostgres,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
		meta:        scanner.ServerMeta{Databases: dbs},
		dbSnaps:     snaps,
	}
	h := newTestHarness(t, fake)
	// Keep real throttle logic (>30 DBs) while using a fast 2ms delay in unit tests.
	h.svc.scanThrottleDelay = 2 * time.Millisecond

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "PG-MANY", Engine: storage.EnginePostgres, Host: "10.9.9.9", AuthMode: storage.AuthPGPassword, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	start := time.Now()
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := h.waitForScanDone(t, 5*time.Second)
	elapsed := time.Since(start)
	if done.Status != "completed" || done.DBCount != 32 {
		t.Fatalf("expected 32 DBs scanned, got status=%q count=%d", done.Status, done.DBCount)
	}
	if elapsed < 50*time.Millisecond {
		t.Fatalf("expected throttled scan (>30 DBs) to take >=50ms, took %v", elapsed)
	}
}

func TestSaveServerResetsAuditOnConnectionChangeAndPreservesOnNameOrOverride(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditAmber,
			EngineVersion: "16.0.1000.6",
			EngineEdition: "Enterprise Edition",
			Issues: []scanner.AuditIssue{
				{Code: "EXCESSIVE_SERVER_ROLE", Severity: "amber", Message: "sysadmin"},
			},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-C1",
		Engine:       storage.EngineMSSQL,
		Host:         "10.0.0.10",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "initial-pass",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer initial: %v", err)
	}

	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}

	// Granting override via GrantAmberOverride and editing Name preserves both amber audit state and override.
	if granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      "SQL-C1",
		DurationMode:           "24h",
		Reason:                 "Catalog inspection before rename check",
		ResponsibilityAccepted: true,
	}); err != nil || !granted.ROOverrideAllowed {
		t.Fatalf("GrantAmberOverride: view=%+v err=%v", granted, err)
	}
	updatedMeta, err := h.svc.SaveServer(SaveServerRequest{
		ID:                srv.ID,
		Name:              "SQL-C1-RENAMED",
		Engine:            storage.EngineMSSQL,
		Host:              "10.0.0.10",
		Port:              1433,
		DefaultDB:         "master",
		AuthMode:          storage.AuthSQL,
		Username:          "tejon_ro",
		TLSMode:           storage.TLSTrue,
		SavePassword:      true,
		ROOverrideAllowed: false,
	})
	if err != nil {
		t.Fatalf("SaveServer rename/override: %v", err)
	}
	if updatedMeta.LastAuditStatus != storage.AuditAmber || updatedMeta.LastAuditJSON == "" || updatedMeta.EngineVersion != "16.0.1000.6" || !updatedMeta.ROOverrideAllowed {
		t.Fatalf("expected amber audit & version & override preserved on name update, got %+v", updatedMeta)
	}

	// Changing host resets audit state, version, and ROOverrideAllowed (and requires password re-entry).
	hostChanged, err := h.svc.SaveServer(SaveServerRequest{
		ID:                srv.ID,
		Name:              "SQL-C1-RENAMED",
		Engine:            storage.EngineMSSQL,
		Host:              "10.0.0.99",
		Port:              1433,
		DefaultDB:         "master",
		AuthMode:          storage.AuthSQL,
		Username:          "tejon_ro",
		Password:          "new-host-pass",
		TLSMode:           storage.TLSTrue,
		SavePassword:      true,
		ROOverrideAllowed: true,
	})
	if err != nil {
		t.Fatalf("SaveServer host change: %v", err)
	}
	if hostChanged.LastAuditStatus != storage.AuditNone || hostChanged.LastAuditJSON != "" || hostChanged.EngineVersion != "" || hostChanged.ROOverrideAllowed {
		t.Fatalf("expected audit/version/override reset after host change, got %+v", hostChanged)
	}
	// StartScan auto-audits -> gets amber and blocks because ROOverrideAllowed was reset to false.
	if _, err := h.svc.StartScan(srv.ID, ""); err == nil || !strings.Contains(err.Error(), "ámbar") {
		t.Fatalf("expected StartScan to block on re-audited amber without override, got %v", err)
	}

	// Re-enable override via GrantAmberOverride, then verify username and password changes also reset audit state.
	if granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      "SQL-C1-RENAMED",
		DurationMode:           "24h",
		Reason:                 "Re-approve override before username change check",
		ResponsibilityAccepted: true,
	}); err != nil || !granted.ROOverrideAllowed {
		t.Fatalf("GrantAmberOverride re-enable: view=%+v err=%v", granted, err)
	}

	userChanged, err := h.svc.SaveServer(SaveServerRequest{
		ID:                srv.ID,
		Name:              "SQL-C1-RENAMED",
		Engine:            storage.EngineMSSQL,
		Host:              "10.0.0.99",
		Port:              1433,
		DefaultDB:         "master",
		AuthMode:          storage.AuthSQL,
		Username:          "other_user",
		Password:          "other-user-pass",
		TLSMode:           storage.TLSTrue,
		SavePassword:      true,
		ROOverrideAllowed: true,
	})
	if err != nil {
		t.Fatalf("SaveServer username change: %v", err)
	}
	if userChanged.LastAuditStatus != storage.AuditNone || userChanged.ROOverrideAllowed {
		t.Fatalf("expected reset on username change, got %+v", userChanged)
	}

	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer after user change: %v", err)
	}
	if granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      "SQL-C1-RENAMED",
		DurationMode:           "24h",
		Reason:                 "Re-approve override before password change check",
		ResponsibilityAccepted: true,
	}); err != nil || !granted.ROOverrideAllowed {
		t.Fatalf("GrantAmberOverride before password change: view=%+v err=%v", granted, err)
	}
	passChanged, err := h.svc.SaveServer(SaveServerRequest{
		ID:                srv.ID,
		Name:              "SQL-C1-RENAMED",
		Engine:            storage.EngineMSSQL,
		Host:              "10.0.0.99",
		Port:              1433,
		DefaultDB:         "master",
		AuthMode:          storage.AuthSQL,
		Username:          "other_user",
		Password:          "new-secret",
		TLSMode:           storage.TLSTrue,
		SavePassword:      true,
		ROOverrideAllowed: true,
	})
	if err != nil {
		t.Fatalf("SaveServer password change: %v", err)
	}
	if passChanged.LastAuditStatus != storage.AuditNone || passChanged.ROOverrideAllowed {
		t.Fatalf("expected reset on password change, got %+v", passChanged)
	}
}

func TestRedAuditAllowsPartialScanWithWarnings(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditRed,
			EngineVersion: "15.0.2000.5",
			Issues: []scanner.AuditIssue{
				{Code: "MISSING_VIEW_SERVER_STATE", Severity: "red", Message: "Missing VIEW SERVER STATE"},
			},
		},
		dbAudits: map[string]scanner.AuditReport{
			"PartialDB": {
				Status: storage.AuditRed,
				Issues: []scanner.AuditIssue{
					{Code: "MISSING_VIEW_DEFINITION", Severity: "red", Message: "Missing VIEW DEFINITION"},
				},
			},
			"BlockedDB": {
				Status: storage.AuditRed,
				Issues: []scanner.AuditIssue{
					{Code: "MISSING_DB_CONNECT", Severity: "red", Message: "Missing CONNECT privilege"},
				},
			},
		},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "PartialDB", State: "ONLINE", Accessible: true},
				{Name: "BlockedDB", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"PartialDB": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-partial-1", SchemaName: "dbo", Name: "PartialTable", ObjectType: "table"},
				},
			},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-RED",
		Engine:       storage.EngineMSSQL,
		Host:         "10.0.0.15",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "limited_ro",
		Password:     "pw",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	rep, err := h.svc.TestAndAuditServer(srv.ID, "")
	if err != nil || rep.Status != storage.AuditRed {
		t.Fatalf("TestAndAuditServer: err=%v status=%q", err, rep.Status)
	}

	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("expected StartScan to allow partial scan on red audit, got err: %v", err)
	}
	done := h.waitForScanDone(t, 3*time.Second)
	if done.Status != "partial" {
		t.Fatalf("expected partial scan on red audit with skipped BlockedDB, got %q (%s)", done.Status, done.ErrorMessage)
	}
	if len(fake.scannedDBs) != 1 || fake.scannedDBs[0] != "PartialDB" {
		t.Fatalf("expected only PartialDB scanned (BlockedDB skipped on MISSING_DB_CONNECT), got %v", fake.scannedDBs)
	}
	joinedWarnings := strings.Join(done.Warnings, "\n")
	if !strings.Contains(joinedWarnings, "MISSING_VIEW_SERVER_STATE") ||
		!strings.Contains(joinedWarnings, "MISSING_VIEW_DEFINITION") ||
		!strings.Contains(joinedWarnings, "MISSING_DB_CONNECT") {
		t.Fatalf("expected partial scan & skip warnings in ScanDoneEvent.Warnings, got: %v", done.Warnings)
	}
}

func TestDeleteServerWaitsForActiveScanToCancel(t *testing.T) {
	startedCh := make(chan string, 2)
	fake := &fakeScanner{
		engine:        storage.EnginePostgres,
		serverAudit:   scanner.AuditReport{Status: storage.AuditGreen},
		startedDBScan: startedCh,
		scanDelay:     400 * time.Millisecond,
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "erp", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"erp": {},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "PG-DEL", Engine: storage.EnginePostgres, Host: "10.0.0.50", AuthMode: storage.AuthPGPassword, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for ScanDatabase to start")
	}

	if err := h.svc.DeleteServer(srv.ID); err != nil {
		t.Fatalf("DeleteServer while scan active: %v", err)
	}
	h.svc.mu.Lock()
	_, stillActive := h.svc.activeScans[srv.ID]
	h.svc.mu.Unlock()
	if stillActive {
		t.Fatalf("expected activeScans entry cleared after DeleteServer")
	}
	servers, err := h.svc.ListServers()
	if err != nil || len(servers) != 0 {
		t.Fatalf("expected 0 servers after DeleteServer, err=%v len=%d", err, len(servers))
	}
}

func TestAIDraftsDoNotOverwriteHumanAnnotationsAndScopedIsolation(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "DB1", State: "ONLINE", Accessible: true},
				{Name: "DB2", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"DB1": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-db1-orders", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
				},
				Columns: []storage.ColumnRecord{
					{ID: "col-db1-status", ObjectID: "obj-db1-orders", OrdinalPos: 1, Name: "Status", DataType: "varchar(20)"},
				},
			},
			"DB2": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-db2-orders", SchemaName: "dbo", Name: "Orders", ObjectType: "table"},
				},
				Columns: []storage.ColumnRecord{
					{ID: "col-db2-status", ObjectID: "obj-db2-orders", OrdinalPos: 1, Name: "Status", DataType: "varchar(20)"},
				},
			},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:     "SQL-SCOPE",
		Engine:   storage.EngineMSSQL,
		Host:     "10.2.2.1",
		AuthMode: storage.AuthSQL,
		Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if srv.TLSMode != storage.TLSTrue {
		t.Fatalf("expected empty TLSMode to default to %q, got %q", storage.TLSTrue, srv.TLSMode)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	if done := h.waitForScanDone(t, 3*time.Second); done.Status != "completed" {
		t.Fatalf("expected completed scan, got %q (%s)", done.Status, done.ErrorMessage)
	}

	db1ObjKey := srv.ID + "/DB1/dbo.Orders"
	db1ColKey := srv.ID + "/DB1/dbo.Orders.Status"
	if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  db1ObjKey,
		Notes:      "Human DB1 Orders note",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation object: %v", err)
	}
	if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "column",
		TargetKey:  db1ColKey,
		Notes:      "Human DB1 Status note",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation column: %v", err)
	}
	// Bare unscoped annotations must not match DB1 or DB2.
	if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  "dbo.Orders",
		Notes:      "Unscoped bare table note",
		Source:     "human",
	}); err != nil {
		t.Fatalf("UpsertAnnotation bare: %v", err)
	}

	// JSON paste draft must skip overwriting human annotation.
	savedDrafts, err := h.svc.ImportAnnotationDraftsJSON(fmt.Sprintf(
		`[{"target_kind":"object","target_key":%q,"notes":"AI overwrite attempt"},{"target_kind":"column","target_key":%q,"notes":"AI col overwrite"},{"target_kind":"object","target_key":"%s/DB2/dbo.Orders","notes":"DB2 AI note"}]`,
		db1ObjKey, db1ColKey, srv.ID,
	))
	if err != nil {
		t.Fatalf("ImportAnnotationDraftsJSON: %v", err)
	}
	if len(savedDrafts) != 1 || savedDrafts[0].TargetKey != srv.ID+"/DB2/dbo.Orders" {
		t.Fatalf("expected only non-human DB2 draft saved, got %+v", savedDrafts)
	}

	// InferDescriptionsWithAI must also skip overwriting human annotations.
	h.svc.setAIInferFunc(func(ctx context.Context, cfg ai.ProviderConfig, apiKey, payload string) ([]ai.AnnotationDraft, error) {
		return []ai.AnnotationDraft{
			{TargetKind: "object", TargetKey: db1ObjKey, Notes: "Infer overwrite attempt"},
			{TargetKind: "column", TargetKey: srv.ID + "/DB2/dbo.Orders.Status", Notes: "DB2 Status AI draft"},
		}, nil
	})
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{Enabled: true, ProviderID: "test", BaseURL: "https://example.invalid", Model: "m"}, "k"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}
	inferred, err := h.svc.InferDescriptionsWithAI(exporter.ExportRequest{ObjectIDs: []string{"obj-db1-orders", "obj-db2-orders"}})
	if err != nil {
		t.Fatalf("InferDescriptionsWithAI: %v", err)
	}
	if len(inferred) != 1 || inferred[0].TargetKey != srv.ID+"/DB2/dbo.Orders.Status" {
		t.Fatalf("expected InferDescriptionsWithAI to skip human DB1 annotation, got %+v", inferred)
	}

	// Verify DB1 vs DB2 isolation in GetObjectDetail.
	d1, err := h.svc.GetObjectDetail("obj-db1-orders")
	if err != nil {
		t.Fatalf("GetObjectDetail DB1: %v", err)
	}
	if len(d1.Annotations) != 2 {
		t.Fatalf("expected 2 scoped annotations on DB1 Orders (excluding bare dbo.Orders and DB2), got %+v", d1.Annotations)
	}
	for _, a := range d1.Annotations {
		if a.Notes != "Human DB1 Orders note" && a.Notes != "Human DB1 Status note" {
			t.Fatalf("unexpected annotation leaked onto DB1 Orders: %+v", a)
		}
	}

	d2, err := h.svc.GetObjectDetail("obj-db2-orders")
	if err != nil {
		t.Fatalf("GetObjectDetail DB2: %v", err)
	}
	if len(d2.Annotations) != 2 {
		t.Fatalf("expected 2 DB2 AI annotations on DB2 Orders, got %+v", d2.Annotations)
	}
	for _, a := range d2.Annotations {
		if !strings.Contains(a.TargetKey, "/DB2/") {
			t.Fatalf("expected only DB2-scoped annotations on DB2 Orders, got %+v", a)
		}
	}
}

func TestScanLifecyclePartialTimestampShutdownAndInterruptedRecovery(t *testing.T) {
	startedCh := make(chan string, 2)
	fake := &fakeScanner{
		engine:        storage.EnginePostgres,
		serverAudit:   scanner.AuditReport{Status: storage.AuditGreen},
		startedDBScan: startedCh,
		scanDelay:     250 * time.Millisecond,
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "appdb", State: "ONLINE", Accessible: true},
			},
			Principals: []storage.PrincipalRecord{
				{ID: "p-kept", Name: "kept_role", PrincipalType: "ROLE"},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"appdb": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-app", SchemaName: "public", Name: "items", ObjectType: "table"},
				},
				Routines: []storage.RoutineRecord{
					{ID: "rt-app", SchemaName: "public", Name: "fn_item", RoutineType: "function", Definition: "SELECT 1;"},
				},
			},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "PG-LIFE", Engine: storage.EnginePostgres, Host: "10.3.3.1", AuthMode: storage.AuthPGPassword, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	// 1. Cancelled scan must NOT update last_scanned_at.
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan 1: %v", err)
	}
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for scan start")
	}
	if err := h.svc.CancelScan(srv.ID); err != nil {
		t.Fatalf("CancelScan: %v", err)
	}
	done := h.waitForScanDone(t, 3*time.Second)
	if done.Status != "cancelled" {
		t.Fatalf("expected cancelled status, got %q", done.Status)
	}
	gotSrv, err := h.store.GetServer(context.Background(), srv.ID)
	if err != nil {
		t.Fatalf("GetServer: %v", err)
	}
	if gotSrv.LastScannedAt != "" {
		t.Fatalf("expected cancelled scan NOT to update last_scanned_at, got %q", gotSrv.LastScannedAt)
	}

	// 2. Full baseline scan populates principals, routines, and last_scanned_at.
	fake.scanDelay = 0
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan 2: %v", err)
	}
	done = h.waitForScanDone(t, 3*time.Second)
	if done.Status != "completed" {
		t.Fatalf("expected completed status, got %q", done.Status)
	}
	gotSrv, _ = h.store.GetServer(context.Background(), srv.ID)
	if gotSrv.LastScannedAt == "" {
		t.Fatal("expected completed scan to set last_scanned_at")
	}

	// 3. Partial section failure (PrincipalsFailed + RoutinesFailed) sets status=="partial" and preserves prior data.
	fake.mu.Lock()
	fake.meta.PrincipalsFailed = true
	fake.meta.Principals = nil
	fake.dbSnaps["appdb"] = scanner.DatabaseSnapshot{
		Objects:        fake.dbSnaps["appdb"].Objects,
		RoutinesFailed: true,
		Routines:       nil,
	}
	fake.mu.Unlock()
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()

	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan 3 partial: %v", err)
	}
	done = h.waitForScanDone(t, 3*time.Second)
	if done.Status != "partial" {
		t.Fatalf("expected partial status on section failure, got %q (%s)", done.Status, done.ErrorMessage)
	}
	prins, err := h.store.ListPrincipals(context.Background(), srv.ID)
	if err != nil || len(prins) != 1 || prins[0].ID != "p-kept" {
		t.Fatalf("expected previously scanned principals preserved on PrincipalsFailed, got %+v err=%v", prins, err)
	}
	dbs, _ := h.store.ListDatabases(context.Background(), srv.ID)
	rts, err := h.store.ListRoutines(context.Background(), dbs[0].ID)
	if err != nil || len(rts) != 1 || rts[0].ID != "rt-app" {
		t.Fatalf("expected previously scanned routines preserved on RoutinesFailed, got %+v err=%v", rts, err)
	}

	// 4. Shutdown cancels active scan and waits for completion before returning.
	fake.mu.Lock()
	fake.meta.PrincipalsFailed = false
	fake.scanDelay = 400 * time.Millisecond
	fake.mu.Unlock()
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan 4 shutdown: %v", err)
	}
	select {
	case <-startedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for scan start before Shutdown")
	}
	h.svc.Shutdown(context.Background())
	h.svc.mu.Lock()
	remaining := len(h.svc.activeScans)
	h.svc.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected Shutdown to wait until activeScans is empty, got %d", remaining)
	}

	// 5. Startup / NewService recovers stale 'running' scan_runs rows to 'interrupted'.
	if err := h.store.CreateScanRun(context.Background(), storage.ScanRun{
		ID:       "stale-run-1",
		ServerID: srv.ID,
		Status:   "running",
	}); err != nil {
		t.Fatalf("CreateScanRun stale: %v", err)
	}
	h.svc.Startup(context.Background())
	runs, err := h.store.ListScanRuns(context.Background(), srv.ID)
	if err != nil {
		t.Fatalf("ListScanRuns: %v", err)
	}
	foundInterrupted := false
	for _, r := range runs {
		if r.ID == "stale-run-1" {
			if r.Status != "interrupted" || r.FinishedAt == "" {
				t.Fatalf("expected stale run marked interrupted with finished_at, got %+v", r)
			}
			foundInterrupted = true
		}
	}
	if !foundInterrupted {
		t.Fatal("stale-run-1 not found in scan_runs")
	}
}

func TestSearchCatalogCapsResultsAndTargetedLookups(t *testing.T) {
	const totalItems = 115
	objects := make([]storage.DBObjectRecord, 0, totalItems)
	columns := make([]storage.ColumnRecord, 0, totalItems)
	routines := make([]storage.RoutineRecord, 0, totalItems)
	for i := 0; i < totalItems; i++ {
		objID := fmt.Sprintf("obj-cap-%03d", i)
		objects = append(objects, storage.DBObjectRecord{
			ID:         objID,
			SchemaName: "dbo",
			Name:       fmt.Sprintf("CapTarget_%03d", i),
			ObjectType: "table",
		})
		columns = append(columns, storage.ColumnRecord{
			ID:         fmt.Sprintf("col-cap-%03d", i),
			ObjectID:   objID,
			OrdinalPos: 1,
			Name:       fmt.Sprintf("cap_col_%03d", i),
			DataType:   "varchar(50)",
		})
		rtName := fmt.Sprintf("sp_other_%03d", i)
		rtDef := fmt.Sprintf("SELECT 1 FROM dbo.CapTarget_%03d WHERE flag = 'CAP_NEEDLE';", i)
		if i < 20 {
			rtName = fmt.Sprintf("sp_cap_named_%03d", i)
		}
		routines = append(routines, storage.RoutineRecord{
			ID:          fmt.Sprintf("rt-cap-%03d", i),
			SchemaName:  "dbo",
			Name:        rtName,
			RoutineType: "procedure",
			Definition:  rtDef,
		})
	}
	fks := []storage.ForeignKeyRecord{
		{
			ID:             "fk-cap-0-1",
			ConstraintName: "FK_Cap0_Cap1",
			SrcObjectID:    "obj-cap-000",
			SrcColumn:      "cap_col_000",
			DstObjectID:    "obj-cap-001",
			DstColumn:      "cap_col_001",
		},
		{
			ID:             "fk-cap-2-3",
			ConstraintName: "FK_Cap2_Cap3",
			SrcObjectID:    "obj-cap-002",
			SrcColumn:      "cap_col_002",
			DstObjectID:    "obj-cap-003",
			DstColumn:      "cap_col_003",
		},
	}

	fake := &fakeScanner{
		engine:      storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0"},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "CapDB", State: "ONLINE", Accessible: true},
			},
			Principals: []storage.PrincipalRecord{
				{ID: "p-cap", Name: "cap_reader", PrincipalType: "SQL_LOGIN"},
			},
			Permissions: []storage.PermissionRecord{
				{ID: "perm-cap-1", PrincipalID: "p-cap", ScopeType: "OBJECT", ObjectName: "dbo.CapTarget_000", PermissionName: "SELECT", State: "GRANT"},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"CapDB": {
				Objects:     objects,
				Columns:     columns,
				ForeignKeys: fks,
				Routines:    routines,
			},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name: "SQL-CAP", Engine: storage.EngineMSSQL, Host: "10.8.8.8", AuthMode: storage.AuthSQL, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	if done := h.waitForScanDone(t, 5*time.Second); done.Status != "completed" {
		t.Fatalf("expected completed scan, got %q (%s)", done.Status, done.ErrorMessage)
	}

	for i := 0; i < totalItems; i++ {
		if _, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
			TargetKind: "object",
			TargetKey:  fmt.Sprintf("%s/CapDB/dbo.CapTarget_%03d", srv.ID, i),
			Notes:      fmt.Sprintf("Note with cap_token_%03d", i),
			Source:     "human",
		}); err != nil {
			t.Fatalf("UpsertAnnotation %d: %v", i, err)
		}
	}

	res, err := h.svc.SearchCatalog("cap")
	if err != nil {
		t.Fatalf("SearchCatalog: %v", err)
	}
	if len(res.Objects) != searchResultCap {
		t.Fatalf("expected %d objects, got %d", searchResultCap, len(res.Objects))
	}
	if len(res.Columns) != searchResultCap {
		t.Fatalf("expected %d columns, got %d", searchResultCap, len(res.Columns))
	}
	if len(res.Routines) != searchResultCap {
		t.Fatalf("expected %d routines, got %d", searchResultCap, len(res.Routines))
	}
	if len(res.Annotations) != searchResultCap {
		t.Fatalf("expected %d annotations, got %d", searchResultCap, len(res.Annotations))
	}

	// Verify GetObjectDetail returns scoped FKs, columns, and annotation.
	detail, err := h.svc.GetObjectDetail("obj-cap-000")
	if err != nil {
		t.Fatalf("GetObjectDetail: %v", err)
	}
	if len(detail.Columns) != 1 || detail.Columns[0].ID != "col-cap-000" {
		t.Fatalf("unexpected columns: %+v", detail.Columns)
	}
	if len(detail.ForeignKeys) != 1 || detail.ForeignKeys[0].ID != "fk-cap-0-1" {
		t.Fatalf("expected only fk-cap-0-1 for obj-cap-000, got %+v", detail.ForeignKeys)
	}
	if len(detail.Annotations) != 1 || !strings.Contains(detail.Annotations[0].Notes, "cap_token_000") {
		t.Fatalf("unexpected annotations: %+v", detail.Annotations)
	}

	// Verify GetRoutineDetail returns decrypted routine directly and errors on missing ID.
	rt, err := h.svc.GetRoutineDetail("rt-cap-050")
	if err != nil || !strings.Contains(rt.Definition, "CAP_NEEDLE") {
		t.Fatalf("GetRoutineDetail: err=%v rt=%+v", err, rt)
	}
	if _, err := h.svc.GetRoutineDetail("rt-does-not-exist"); err == nil {
		t.Fatal("expected error for non-existent routine")
	}

	// Verify PreviewAIContext via targeted buildExportDatasetForRequest matches full buildExportDataset render.
	fullDS, err := h.svc.buildExportDataset(context.Background())
	if err != nil {
		t.Fatalf("buildExportDataset: %v", err)
	}
	for _, includePerms := range []bool{false, true} {
		req := exporter.ExportRequest{
			ObjectIDs:          []string{"obj-cap-000"},
			RoutineIDs:         []string{"rt-cap-050"},
			IncludePermissions: includePerms,
			Format:             exporter.FormatMarkdown,
			RedactHosts:        true,
		}
		got, err := h.svc.PreviewAIContext(req)
		if err != nil {
			t.Fatalf("PreviewAIContext(perms=%v): %v", includePerms, err)
		}
		want, err := exporter.Render(req, fullDS)
		if err != nil {
			t.Fatalf("exporter.Render(perms=%v): %v", includePerms, err)
		}
		if got.Content != want.Content {
			t.Fatalf("PreviewAIContext(perms=%v) mismatch vs full render:\ngot:\n%s\nwant:\n%s", includePerms, got.Content, want.Content)
		}
		if !strings.Contains(got.Content, "dbo.CapTarget_001") {
			t.Fatalf("expected FK target table name dbo.CapTarget_001 in PreviewAIContext output")
		}
	}
}

func TestDesktopModeEnforcesNativeDialogsAndImportAllowlist(t *testing.T) {
	fake := &fakeScanner{
		engine:      storage.EnginePostgres,
		serverAudit: scanner.AuditReport{Status: storage.AuditGreen},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{{Name: "AppDB", State: "ONLINE", Accessible: true}},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"AppDB": {
				Objects: []storage.DBObjectRecord{
					{ID: "obj-desk-1", SchemaName: "public", Name: "accounts", ObjectType: "table"},
				},
			},
		},
	}
	h1 := newTestHarness(t, fake)
	h2 := newTestHarness(t, fake)

	srv, err := h1.svc.SaveServer(SaveServerRequest{
		Name: "PG-DESK", Engine: storage.EnginePostgres, Host: "10.7.7.7", AuthMode: storage.AuthPGPassword, Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h1.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	if done := h1.waitForScanDone(t, 3*time.Second); done.Status != "completed" {
		t.Fatalf("expected completed scan, got %q", done.Status)
	}

	// Simulate desktop runtime context (s.ctx != nil).
	h1.svc.Startup(context.Background())
	h2.svc.Startup(context.Background())

	safeCtxPath := filepath.Join(h1.dir, "native-context.md")
	h1.svc.setSaveDialog(func(ctx context.Context, opts runtime.SaveDialogOptions) (string, error) {
		return safeCtxPath, nil
	})
	savedCtx, err := h1.svc.SaveAIContextFile(exporter.ExportRequest{ObjectIDs: []string{"obj-desk-1"}})
	if err != nil || savedCtx != safeCtxPath {
		t.Fatalf("SaveAIContextFile desktop dialog: err=%v path=%q", err, savedCtx)
	}

	safeBundlePath := filepath.Join(h1.dir, "native-team.tejonmap")
	h1.svc.setSaveDialog(func(ctx context.Context, opts runtime.SaveDialogOptions) (string, error) {
		return safeBundlePath, nil
	})
	if _, err := h1.svc.ExportTeamBundle(ExportBundleRequest{ExportedBy: "alice", AnonymizeHosts: true}); err == nil {
		t.Fatal("expected ExportTeamBundle without passphrase to fail")
	}
	exportedBundle, err := h1.svc.ExportTeamBundle(ExportBundleRequest{
		ExportedBy:     "alice",
		Passphrase:     "team-native-pass",
		AnonymizeHosts: true,
	})
	if err != nil || exportedBundle != safeBundlePath {
		t.Fatalf("ExportTeamBundle desktop dialog: err=%v path=%q", err, exportedBundle)
	}

	// Preview/Import without native SelectBundleFile must be rejected in desktop mode.
	if _, err := h2.svc.PreviewTeamBundle(PreviewBundleRequest{Passphrase: "team-native-pass"}); err == nil || !strings.Contains(err.Error(), "selector nativo") {
		t.Fatalf("expected native selector error on PreviewTeamBundle, got %v", err)
	}
	if _, err := h2.svc.ImportTeamBundle(ImportTeamBundleRequest{
		Passphrase:     "team-native-pass",
		ImportMode:     "merge",
		Policy:         "reject_downgrade",
		ExpectedSHA256: "deadbeef",
	}); err == nil || !strings.Contains(err.Error(), "selector nativo") {
		t.Fatalf("expected native selector error on ImportTeamBundle, got %v", err)
	}

	// After selecting via SelectBundleFile (returns basename only), preview and import succeed.
	h2.svc.setOpenDialog(func(ctx context.Context, opts runtime.OpenDialogOptions) (string, error) {
		return safeBundlePath, nil
	})
	chosen, err := h2.svc.SelectBundleFile()
	if err != nil || chosen != filepath.Base(safeBundlePath) {
		t.Fatalf("SelectBundleFile: err=%v chosen=%q (want %q)", err, chosen, filepath.Base(safeBundlePath))
	}
	preview, err := h2.svc.PreviewTeamBundle(PreviewBundleRequest{Passphrase: "team-native-pass"})
	if err != nil || preview.Status != "ready_to_merge" {
		t.Fatalf("PreviewTeamBundle after SelectBundleFile: err=%v preview=%+v", err, preview)
	}
	imported, err := h2.svc.ImportTeamBundle(ImportTeamBundleRequest{
		Passphrase:     "team-native-pass",
		ImportMode:     "merge",
		Policy:         "reject_downgrade",
		ExpectedSHA256: preview.ContentSHA256,
	})
	if err != nil || imported.Preview.Status != "ready_to_merge" {
		t.Fatalf("ImportTeamBundle after SelectBundleFile: err=%v imported=%+v", err, imported)
	}

	// Oversized bundle file rejected by readBundleFileBounded without exhausting memory.
	hugePath := filepath.Join(h2.dir, "oversized.tejonmap")
	f, fErr := os.Create(hugePath)
	if fErr != nil {
		t.Fatalf("Create hugePath: %v", fErr)
	}
	if truncErr := f.Truncate(MaxBundleFileBytes + 1); truncErr != nil {
		_ = f.Close()
		t.Fatalf("Truncate hugePath: %v", truncErr)
	}
	_ = f.Close()
	if _, err := h2.svc.previewTeamBundleFromPath(hugePath, PreviewBundleRequest{Passphrase: "team-native-pass"}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("expected oversized bundle error from previewTeamBundleFromPath, got %v", err)
	}
}

func TestConnectionDraftListPrincipalsAndListServerDatabases(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditGreen,
			EngineVersion: "16.0.1000.6",
			EngineEdition: "Standard Edition",
		},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "CoreDB", State: "ONLINE", Accessible: true},
				{Name: "AuditDB", State: "ONLINE", Accessible: true},
			},
			Principals: []storage.PrincipalRecord{
				{ID: "p-alice", Name: "alice_ro", PrincipalType: "SQL_LOGIN"},
				{ID: "p-role", Name: "db_datareader", PrincipalType: "SERVER_ROLE"},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"CoreDB":  {},
			"AuditDB": {},
		},
	}
	h := newTestHarness(t, fake)

	h.kr.mu.Lock()
	krEntriesBefore := len(h.kr.data)
	h.kr.mu.Unlock()

	// 1. Draft test on unsaved server must not persist to SQLite or keyring.
	rep, err := h.svc.TestConnectionDraft(SaveServerRequest{
		Name:         "Unsaved Draft",
		Engine:       storage.EngineMSSQL,
		Host:         "10.20.30.40",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "draft_user",
		Password:     "draft-secret",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil || rep.Status != storage.AuditGreen || rep.EngineVersion != "16.0.1000.6" {
		t.Fatalf("TestConnectionDraft unsaved: err=%v rep=%+v", err, rep)
	}
	if fake.lastTestCfg.Password != "draft-secret" {
		t.Fatalf("expected draft password forwarded to scanner, got %q", fake.lastTestCfg.Password)
	}
	servers, err := h.svc.ListServers()
	if err != nil || len(servers) != 0 {
		t.Fatalf("expected 0 persisted servers after TestConnectionDraft, err=%v len=%d", err, len(servers))
	}
	h.kr.mu.Lock()
	krEntriesAfter := len(h.kr.data)
	h.kr.mu.Unlock()
	if krEntriesAfter != krEntriesBefore {
		t.Fatalf("expected keyring entries unchanged (%d) after TestConnectionDraft, got %d", krEntriesBefore, krEntriesAfter)
	}

	if _, err := h.svc.TestConnectionDraft(SaveServerRequest{Engine: storage.EngineMSSQL, AuthMode: storage.AuthSQL}); err == nil {
		t.Fatal("expected validation error for empty host in TestConnectionDraft")
	}

	// 2. Draft test on existing saved server with unchanged connection target resolves saved keyring secret,
	// whereas changing host without re-entering password is rejected.
	srv1, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "SQL-1",
		Engine:       storage.EngineMSSQL,
		Host:         "10.0.0.10",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "saved-pw-123",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer srv1: %v", err)
	}
	if _, err := h.svc.TestConnectionDraft(SaveServerRequest{
		ID:           srv1.ID,
		Name:         "SQL-1 Edited",
		Engine:       storage.EngineMSSQL,
		Host:         "10.0.0.99",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	}); err == nil {
		t.Fatal("expected TestConnectionDraft to reject saved password on changed host")
	}
	if _, err := h.svc.TestConnectionDraft(SaveServerRequest{
		ID:           srv1.ID,
		Name:         "SQL-1 Edited",
		Engine:       storage.EngineMSSQL,
		Host:         "10.0.0.10",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "tejon_ro",
		Password:     "",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	}); err != nil {
		t.Fatalf("TestConnectionDraft existing with saved password: %v", err)
	}
	if fake.lastTestCfg.Password != "saved-pw-123" {
		t.Fatalf("expected saved password resolved for draft test, got %q", fake.lastTestCfg.Password)
	}
	storedSrv1, err := h.store.GetServer(context.Background(), srv1.ID)
	if err != nil || storedSrv1.Host != "10.0.0.10" {
		t.Fatalf("expected saved server host untouched after TestConnectionDraft, err=%v host=%q", err, storedSrv1.Host)
	}

	// 3. Scan srv1 and populate srv2 to verify ListPrincipals and ListServerDatabases filtering.
	if _, err := h.svc.StartScan(srv1.ID, ""); err != nil {
		t.Fatalf("StartScan srv1: %v", err)
	}
	if done := h.waitForScanDone(t, 3*time.Second); done.Status != "completed" {
		t.Fatalf("expected completed scan for srv1, got %q", done.Status)
	}

	srv2, err := h.svc.SaveServer(SaveServerRequest{
		Name:     "SQL-2",
		Engine:   storage.EngineMSSQL,
		Host:     "10.0.0.20",
		AuthMode: storage.AuthSQL,
		Username: "ro",
	})
	if err != nil {
		t.Fatalf("SaveServer srv2: %v", err)
	}
	if err := h.store.ReplaceServerMeta(context.Background(), srv2.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{
			{ID: "db-srv2-1", ServerID: srv2.ID, Name: "BillingDB", State: "ONLINE", Accessible: true},
		},
		Principals: []storage.PrincipalRecord{
			{ID: "p-bob", Name: "bob_reader", PrincipalType: "SQL_LOGIN"},
		},
		ScannedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}); err != nil {
		t.Fatalf("ReplaceServerMeta srv2: %v", err)
	}

	srv1Prins, err := h.svc.ListPrincipals(srv1.ID, "")
	if err != nil || len(srv1Prins) != 2 {
		t.Fatalf("ListPrincipals(srv1): err=%v len=%d", err, len(srv1Prins))
	}
	allBob, err := h.svc.ListPrincipals("", "BOB")
	if err != nil || len(allBob) != 1 || allBob[0].ID != "p-bob" {
		t.Fatalf("ListPrincipals('', 'BOB'): err=%v res=%+v", err, allBob)
	}
	byType, err := h.svc.ListPrincipals("", "server_role")
	if err != nil || len(byType) != 1 || byType[0].ID != "p-role" {
		t.Fatalf("ListPrincipals('', 'server_role'): err=%v res=%+v", err, byType)
	}

	srv1DBs, err := h.svc.ListServerDatabases(srv1.ID)
	if err != nil || len(srv1DBs) != 2 {
		t.Fatalf("ListServerDatabases(srv1): err=%v len=%d", err, len(srv1DBs))
	}
	allDBs, err := h.svc.ListServerDatabases("")
	if err != nil || len(allDBs) != 3 {
		t.Fatalf("ListServerDatabases(''): err=%v len=%d", err, len(allDBs))
	}
}

func TestAIConnectionModelsKeyDeletionAndValidation(t *testing.T) {
	h := newTestHarness(t)
	if err := h.svc.AcceptDisclaimer(); err != nil {
		t.Fatalf("AcceptDisclaimer: %v", err)
	}
	if _, err := h.svc.SetLocale("es"); err != nil {
		t.Fatalf("SetLocale: %v", err)
	}

	// Reject remote http:// when enabling AI.
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "http://api.openai.com/v1",
		Model:      "gpt-4o-mini",
	}, "sk-secret"); err == nil {
		t.Fatal("expected SaveAIConfig to reject remote http:// when Enabled=true")
	}

	// Valid save populates SavedKeyProviders and normalized defaults.
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:          true,
		ProviderID:       "openai",
		BaseURL:          "https://api.openai.com/v1",
		Model:            "gpt-4o-mini",
		TimeoutSeconds:   180,
		ResponseLanguage: "es",
	}, "sk-stored-1"); err != nil {
		t.Fatalf("SaveAIConfig valid: %v", err)
	}

	view, err := h.svc.GetAIConfig()
	if err != nil {
		t.Fatalf("GetAIConfig: %v", err)
	}
	if !view.HasAPIKey || len(view.SavedKeyProviders) != 1 || view.SavedKeyProviders[0] != "openai" {
		t.Fatalf("expected SavedKeyProviders=[openai], got %+v", view)
	}
	if view.TimeoutSeconds != 180 || view.ResponseLanguage != "es" {
		t.Fatalf("unexpected timeout/language in AIConfigView: %+v", view)
	}

	// TestAIConnection resolves stored keyring key when draft apiKey is empty and localizes message.
	var gotKey string
	h.svc.setAITestFunc(func(ctx context.Context, cfg ai.ProviderConfig, apiKey string) ai.ConnectionTestResult {
		gotKey = apiKey
		return ai.ConnectionTestResult{
			OK:              true,
			LatencyMS:       45,
			ProviderID:      cfg.ProviderID,
			Endpoint:        cfg.BaseURL + "/models",
			Model:           cfg.Model,
			ModelVerified:   true,
			AvailableModels: []string{"gpt-4o-mini", "gpt-4.1"},
		}
	})
	testRes, err := h.svc.TestAIConnection(ai.ProviderConfig{
		ProviderID: "openai",
		BaseURL:    "https://api.openai.com/v1",
		Model:      "gpt-4o-mini",
	}, "")
	if err != nil || !testRes.OK || gotKey != "sk-stored-1" {
		t.Fatalf("unexpected TestAIConnection result: res=%+v gotKey=%q err=%v", testRes, gotKey, err)
	}
	if !strings.Contains(strings.ToLower(testRes.Message), "verificada") {
		t.Fatalf("expected localized Spanish OK message, got %q", testRes.Message)
	}

	// ListAIModels also resolves stored keyring key.
	h.svc.setAIListModelsFunc(func(ctx context.Context, cfg ai.ProviderConfig, apiKey string) ([]string, error) {
		if apiKey != "sk-stored-1" {
			t.Fatalf("expected stored key, got %q", apiKey)
		}
		return []string{"gpt-4o-mini", "o4-mini"}, nil
	})
	models, err := h.svc.ListAIModels(ai.ProviderConfig{
		ProviderID: "openai",
		BaseURL:    "https://api.openai.com/v1",
	}, "")
	if err != nil || len(models) != 2 {
		t.Fatalf("unexpected ListAIModels result: models=%v err=%v", models, err)
	}

	// DeleteAIAPIKey clears stored key from SavedKeyProviders.
	if err := h.svc.DeleteAIAPIKey("openai"); err != nil {
		t.Fatalf("DeleteAIAPIKey: %v", err)
	}
	viewAfter, err := h.svc.GetAIConfig()
	if err != nil {
		t.Fatalf("GetAIConfig after delete: %v", err)
	}
	if viewAfter.HasAPIKey || len(viewAfter.SavedKeyProviders) != 0 {
		t.Fatalf("expected key cleared after delete, got %+v", viewAfter)
	}
}

func TestSavedQueriesBookmarksAndSmartContextLifecycle(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditGreen,
			EngineVersion: "16.0.1000.6",
		},
		queryRes: scanner.ReadOnlyQueryResult{
			Columns: []string{"ticket_id", "amount"},
			Rows:    [][]any{{101, 4500}},
		},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "Estacionamiento-SQL",
		Engine:       storage.EngineMSSQL,
		Host:         "10.10.0.20",
		Port:         1433,
		DefaultDB:    "ParkingDB",
		AuthMode:     storage.AuthSQL,
		Username:     "tejonmap_ro",
		Password:     "ro-secret",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}

	ctx := context.Background()
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-park", Name: "ParkingDB", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-park", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{
			{ID: "obj-tickets", SchemaName: "dbo", Name: "Tickets", ObjectType: "table", Description: "Cobro de estacionamiento"},
			{ID: "obj-tarifas", SchemaName: "dbo", Name: "Tarifas", ObjectType: "table", Description: "Tarifas vigentes"},
		},
		Columns: []storage.ColumnRecord{
			{ID: "c1", ObjectID: "obj-tickets", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
			{ID: "c2", ObjectID: "obj-tickets", OrdinalPos: 2, Name: "tarifa_id", DataType: "int"},
			{ID: "c3", ObjectID: "obj-tarifas", OrdinalPos: 1, Name: "id", DataType: "int", IsPK: true},
		},
		ForeignKeys: []storage.ForeignKeyRecord{
			{ID: "fk-1", ConstraintName: "FK_Tickets_Tarifas", SrcObjectID: "obj-tickets", SrcColumn: "tarifa_id", DstObjectID: "obj-tarifas", DstColumn: "id"},
		},
		Routines: []storage.RoutineRecord{
			{ID: "rt-close", SchemaName: "dbo", Name: "sp_CerrarTicket", RoutineType: "procedure", Definition: "CREATE PROCEDURE dbo.sp_CerrarTicket AS SELECT * FROM dbo.Tickets"},
		},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	// 1. SaveSavedQuery blocks writes and saves valid SELECT queries.
	if _, err := h.svc.SaveSavedQuery(storage.SavedQueryRecord{
		ServerID: srv.ID,
		Title:    "Bad Write",
		SQLText:  "DELETE FROM dbo.Tickets",
	}); err == nil || !strings.Contains(err.Error(), "Solo Lectura") {
		t.Fatalf("expected SaveSavedQuery write block in Spanish, got %v", err)
	}

	savedQ, err := h.svc.SaveSavedQuery(storage.SavedQueryRecord{
		ServerID:           srv.ID,
		DatabaseID:         "db-park",
		DatabaseName:       "ParkingDB",
		Title:              "Boletas del dia",
		Description:        "Consulta ejemplo de tickets de estacionamiento",
		SQLText:            "SELECT TOP 20 ticket_id, amount FROM dbo.Tickets",
		GroupName:          "Cobros",
		Tags:               []string{"ejemplo", "tickets"},
		IsFavorite:         true,
		RelatedRoutineID:   "rt-close",
		RecommendedAccount: "tejonmap_ro",
	})
	if err != nil {
		t.Fatalf("SaveSavedQuery valid: %v", err)
	}

	filtered, err := h.svc.ListSavedQueries(srv.ID, "db-park", "Cobros", "ejemplo", true, "Tickets")
	if err != nil || len(filtered) != 1 || filtered[0].ID != savedQ.ID {
		t.Fatalf("unexpected ListSavedQueries filtered result: %+v err=%v", filtered, err)
	}

	// 2. ExecuteReadOnlyQuery blocks writes and runs valid SELECT; row data never leaks to PreviewAIContext.
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "ParkingDB",
		SQLText:      "UPDATE dbo.Tickets SET amount = 0",
	}); err == nil {
		t.Fatal("expected ExecuteReadOnlyQuery to block UPDATE")
	}

	execRes, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID:     srv.ID,
		DatabaseName: "ParkingDB",
		SQLText:      savedQ.SQLText,
		MaxRows:      50,
	})
	if err != nil || execRes.RowCount != 1 || fake.queryCalls != 1 {
		t.Fatalf("ExecuteReadOnlyQuery failed: res=%+v calls=%d err=%v", execRes, fake.queryCalls, err)
	}

	// 3. Export / Delete / Import JSON round-trip & write-rejection.
	exportedJSON, err := h.svc.ExportSavedQueriesJSON([]string{savedQ.ID})
	if err != nil || !strings.Contains(exportedJSON, "Boletas del dia") {
		t.Fatalf("ExportSavedQueriesJSON failed: %v", err)
	}
	if _, err := h.svc.ImportSavedQueriesJSON(`[{"title":"Bad","sql_text":"DROP TABLE dbo.Tickets"}]`, srv.ID); err == nil {
		t.Fatal("expected ImportSavedQueriesJSON to reject write SQL")
	}
	if err := h.svc.DeleteSavedQuery(savedQ.ID); err != nil {
		t.Fatalf("DeleteSavedQuery: %v", err)
	}
	reimported, err := h.svc.ImportSavedQueriesJSON(exportedJSON, srv.ID)
	if err != nil || len(reimported) != 1 || reimported[0].Title != "Boletas del dia" {
		t.Fatalf("ImportSavedQueriesJSON round-trip failed: %+v err=%v", reimported, err)
	}

	// 4. Bookmarks lifecycle on SP.
	bm, err := h.svc.UpsertCatalogBookmark(storage.CatalogBookmarkRecord{
		TargetKind:         "routine",
		TargetID:           "rt-close",
		ServerID:           srv.ID,
		DatabaseID:         "db-park",
		Label:              "dbo.sp_CerrarTicket",
		GroupName:          "Ejemplos SP",
		Tags:               []string{"ejemplo"},
		IsFavorite:         true,
		RecommendedAccount: "tejonmap_ro",
		Notes:              "Cierre de boleta",
	})
	if err != nil || bm.ID == "" {
		t.Fatalf("UpsertCatalogBookmark: %v", err)
	}
	bms, err := h.svc.ListCatalogBookmarks("routine", "Ejemplos SP", "ejemplo", true, "CerrarTicket")
	if err != nil || len(bms) != 1 {
		t.Fatalf("ListCatalogBookmarks: %+v err=%v", bms, err)
	}

	// 5. SuggestSmartContext finds matched table + 1-hop FK + SP + saved query within budget.
	smart, err := h.svc.SuggestSmartContext(rag.SmartContextRequest{
		Query:               "estacionamiento tickets",
		ServerID:            srv.ID,
		DatabaseID:          "db-park",
		TokenBudget:         6000,
		IncludeFKNeighbors:  true,
		IncludeRoutines:     true,
		IncludeSavedQueries: true,
	})
	if err != nil || len(smart.ObjectIDs) < 2 || len(smart.RoutineIDs) != 1 || len(smart.SavedQueryIDs) != 1 {
		t.Fatalf("unexpected SuggestSmartContext graph expansion: %+v err=%v", smart, err)
	}

	// 6. PreviewAIContext includes SavedQueryIDs SQL without leaking row data or secrets.
	expRes, err := h.svc.PreviewAIContext(exporter.ExportRequest{
		ObjectIDs:     []string{"obj-tickets"},
		SavedQueryIDs: []string{reimported[0].ID},
		Format:        exporter.FormatMarkdown,
		RedactHosts:   true,
	})
	if err != nil {
		t.Fatalf("PreviewAIContext with SavedQueryIDs failed: %v", err)
	}
	if expRes.PrivacySummary.RowDataIncluded {
		t.Fatal("RowDataIncluded must always be false")
	}
	if !strings.Contains(expRes.Content, "Boletas del dia") || !strings.Contains(expRes.Content, "SELECT TOP 20") {
		t.Fatalf("expected exported markdown to contain saved query definition, got:\n%s", expRes.Content)
	}
	if strings.Contains(expRes.Content, "4500") || strings.Contains(expRes.Content, "ro-secret") {
		t.Fatalf("sensitive query row data or credential leaked into context export")
	}
}

func TestExportReadOnlyQueryToFileStreamingAndCancel(t *testing.T) {
	rows600 := make([][]any, 600)
	for i := range rows600 {
		rows600[i] = []any{i + 1, fmt.Sprintf("PAT%03d", i+1), (i + 1) * 100}
	}
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditGreen,
			EngineVersion: "16.0.1000.6",
		},
		streamCols: []string{
			"ticket_id",
			"patente",
			"monto",
		},
		streamRows: rows600,
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "StreamingSQL",
		Engine:       storage.EngineMSSQL,
		Host:         "10.10.0.21",
		Port:         1433,
		DefaultDB:    "ParkingDB",
		AuthMode:     storage.AuthSQL,
		Username:     "tejonmap_ro",
		Password:     "ro-secret",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}

	// 1. Write SQL must be blocked immediately.
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "DELETE FROM dbo.Tickets",
		Format:   "csv",
	}); err == nil || !strings.Contains(err.Error(), "Solo Lectura") {
		t.Fatalf("expected RO shield error on streaming export, got %v", err)
	}

	// 2. Full 600-row streaming exports across CSV, TSV, JSON, and Markdown with column filtering.
	for _, tc := range []struct {
		fmt      string
		filename string
	}{
		{"csv", "full.csv"},
		{"tsv", "full.tsv"},
		{"json", "full.json"},
		{"md", "full.md"},
	} {
		outPath := filepath.Join(h.dir, tc.filename)
		h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
			return outPath, nil
		})
		res, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
			ExportID:        "exp-" + tc.fmt,
			ServerID:        srv.ID,
			DatabaseName:    "ParkingDB",
			SQLText:         "SELECT ticket_id, patente, monto FROM dbo.Tickets",
			SelectedColumns: []string{"ticket_id", "monto"},
			Format:          tc.fmt,
			DefaultFilename: tc.filename,
		})
		if err != nil {
			t.Fatalf("ExportReadOnlyQueryToFile(%s) failed: %v", tc.fmt, err)
		}
		if res.RowCount != 600 || res.Cancelled || res.FilePath != filepath.Clean(outPath) {
			t.Fatalf("unexpected export(%s) result: %+v", tc.fmt, res)
		}
		rawBytes, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", tc.filename, err)
		}
		content := string(rawBytes)
		if !strings.Contains(content, "60000") || strings.Contains(content, "patente") || strings.Contains(content, "PAT600") {
			t.Fatalf("export(%s) did not preserve full 600 rows & column filter properly:\n%.300s", tc.fmt, content)
		}
		if tc.fmt == "tsv" && (!strings.HasPrefix(content, "\uFEFFticket_id\tmonto") || !strings.Contains(content, "1\t100")) {
			t.Fatalf("expected UTF-8 BOM and tab-delimited TSV content, got:\n%.200s", content)
		}
	}

	// 3. Cancellation removes temp files, leaves target untouched, and returns Cancelled: true.
	fake.mu.Lock()
	fake.streamDelay = 5 * time.Millisecond
	fake.streamStarted = make(chan struct{}, 1)
	fake.mu.Unlock()

	cancelTarget := filepath.Join(h.dir, "cancelled.csv")
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) {
		return cancelTarget, nil
	})
	doneCh := make(chan ExportReadOnlyQueryResult, 1)
	errCh := make(chan error, 1)
	go func() {
		r, e := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
			ExportID: "exp-cancel",
			ServerID: srv.ID,
			SQLText:  "SELECT ticket_id, patente, monto FROM dbo.Tickets",
			Format:   "csv",
		})
		doneCh <- r
		errCh <- e
	}()

	<-fake.streamStarted
	if err := h.svc.CancelQueryExport("exp-cancel"); err != nil {
		t.Fatalf("CancelQueryExport: %v", err)
	}
	res := <-doneCh
	if err := <-errCh; err != nil {
		t.Fatalf("expected nil error on cancelled export, got %v", err)
	}
	if !res.Cancelled {
		t.Fatalf("expected Cancelled=true, got %+v", res)
	}
	if _, statErr := os.Stat(cancelTarget); !os.IsNotExist(statErr) {
		t.Fatalf("cancelled export must not create target file %q", cancelTarget)
	}
}

func TestAmberQueryBlockAndPasswordReentryAndVaultLifecycle(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditAmber,
			EngineVersion: "16.0.1000.6",
			Issues:        []scanner.AuditIssue{{Code: "SYSADMIN", Severity: "amber", Message: "sysadmin"}},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:              "AmberSQL",
		Engine:            storage.EngineMSSQL,
		Host:              "10.10.0.50",
		Port:              1433,
		DefaultDB:         "master",
		AuthMode:          storage.AuthSQL,
		Username:          "sa_ops",
		Password:          "initial-secret",
		TLSMode:           storage.TLSTrue,
		SavePassword:      true,
		ROOverrideAllowed: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if srv.ROOverrideAllowed {
		t.Fatalf("SaveServer must ignore ROOverrideAllowed on create")
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}
	// Enable catalog override via GrantAmberOverride on amber server; ad-hoc queries and streaming exports must STILL be blocked.
	if granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Catalog inspection only; ad-hoc must stay blocked",
		ResponsibilityAccepted: true,
	}); err != nil || !granted.ROOverrideAllowed {
		t.Fatalf("GrantAmberOverride: view=%+v err=%v", granted, err)
	}

	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
	}); err == nil || !strings.Contains(strings.ToUpper(err.Error()), "ÁMBAR") {
		t.Fatalf("expected AMBER query block even with ROOverrideAllowed=true, got %v", err)
	}
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
		Format:   "csv",
	}); err == nil || !strings.Contains(strings.ToUpper(err.Error()), "ÁMBAR") {
		t.Fatalf("expected AMBER streaming export block even with ROOverrideAllowed=true, got %v", err)
	}

	// Changing host in TestConnectionDraft or SaveServer without re-entering password must fail.
	if _, err := h.svc.TestConnectionDraft(SaveServerRequest{
		ID:           srv.ID,
		Name:         srv.Name,
		Engine:       srv.Engine,
		Host:         "evil-host.local",
		Port:         srv.Port,
		AuthMode:     srv.AuthMode,
		Username:     srv.Username,
		SavePassword: true,
	}); err == nil {
		t.Fatal("expected TestConnectionDraft to reject reused password after host change")
	}
	if _, err := h.svc.SaveServer(SaveServerRequest{
		ID:           srv.ID,
		Name:         srv.Name,
		Engine:       srv.Engine,
		Host:         "evil-host.local",
		Port:         srv.Port,
		AuthMode:     srv.AuthMode,
		Username:     srv.Username,
		SavePassword: true,
	}); err == nil {
		t.Fatal("expected SaveServer to reject keeping old password after host change")
	}

	// Vault passphrase management through Service: setup -> lock -> unlock -> change -> disable.
	if err := h.svc.LockVault(); err == nil {
		t.Fatal("expected LockVault rejected when no passphrase is enabled")
	}
	if err := h.svc.SetMasterPassphrase("master-1"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	if st, err := h.svc.GetAppStatus(); err != nil || st.VaultUnlocked || !st.PassphraseEnabled {
		t.Fatalf("expected locked vault with passphrase enabled, got %+v err=%v", st, err)
	}
	if err := h.svc.UnlockVault("master-1"); err != nil {
		t.Fatalf("UnlockVault: %v", err)
	}
	if err := h.svc.ChangeMasterPassphrase("master-1", "master-2"); err != nil {
		t.Fatalf("ChangeMasterPassphrase: %v", err)
	}
	if err := h.svc.DisableMasterPassphrase("master-2"); err != nil {
		t.Fatalf("DisableMasterPassphrase: %v", err)
	}
	if st, err := h.svc.GetAppStatus(); err != nil || st.PassphraseEnabled || !st.VaultUnlocked {
		t.Fatalf("expected unlocked vault with passphrase disabled, got %+v err=%v", st, err)
	}
}

func TestAdHocQueryAuditGate(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditAmber,
			EngineVersion: "16.0.1000.6",
			Issues:        []scanner.AuditIssue{{Code: "SYSADMIN", Severity: "amber", Message: "sysadmin"}},
		},
		queryRes: scanner.ReadOnlyQueryResult{
			Columns: []string{"ok"},
			Rows:    [][]any{{1}},
		},
		streamCols: []string{"ok"},
		streamRows: [][]any{{1}},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "GateSQL",
		Engine:       storage.EngineMSSQL,
		Host:         "10.10.0.60",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "reader",
		Password:     "secret-1",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}

	// 1. Unaudited server (AuditNone) must block both execution and export with localized query.blocked_unaudited.
	wantUnaudited := msg(h.svc.currentLocale(), "query.blocked_unaudited")
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
	}); err == nil || !strings.Contains(err.Error(), wantUnaudited) {
		t.Fatalf("expected AuditNone query block containing %q, got %v", wantUnaudited, err)
	}
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
		Format:   "csv",
	}); err == nil || !strings.Contains(err.Error(), wantUnaudited) {
		t.Fatalf("expected AuditNone export block containing %q, got %v", wantUnaudited, err)
	}

	// 2. AuditAmber must block even with active GrantAmberOverride (checked in en locale as well).
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer amber: %v", err)
	}
	if granted, err := h.svc.GrantAmberOverride(GrantAmberOverrideRequest{
		ServerID:               srv.ID,
		ConfirmServerName:      srv.Name,
		DurationMode:           "24h",
		Reason:                 "Catalog inspection only; ad-hoc query must still fail",
		ResponsibilityAccepted: true,
	}); err != nil || !granted.ROOverrideAllowed {
		t.Fatalf("GrantAmberOverride: view=%+v err=%v", granted, err)
	}
	if _, err := h.svc.SetLocale("en"); err != nil {
		t.Fatalf("SetLocale en: %v", err)
	}
	wantAmberEn := msg("en", "query.blocked_amber")
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
	}); err == nil || !strings.Contains(err.Error(), wantAmberEn) {
		t.Fatalf("expected English AuditAmber query block %q, got %v", wantAmberEn, err)
	}

	// 3. Editing an AuditAmber server host resets audit status back to AuditNone.
	if _, err := h.svc.SaveServer(SaveServerRequest{
		ID:           srv.ID,
		Name:         srv.Name,
		Engine:       srv.Engine,
		Host:         "10.10.0.61",
		Port:         srv.Port,
		DefaultDB:    srv.DefaultDB,
		AuthMode:     srv.AuthMode,
		Username:     srv.Username,
		Password:     "secret-2",
		TLSMode:      srv.TLSMode,
		SavePassword: true,
	}); err != nil {
		t.Fatalf("SaveServer edit host: %v", err)
	}
	wantUnauditedEn := msg("en", "query.blocked_unaudited")
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
	}); err == nil || !strings.Contains(err.Error(), wantUnauditedEn) {
		t.Fatalf("expected edited amber server reset to AuditNone (%q), got %v", wantUnauditedEn, err)
	}

	// 4. AuditRed allows read-only queries (still protected by SQL shield and RO tx).
	fake.serverAudit.Status = storage.AuditRed
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer red: %v", err)
	}
	if res, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
	}); err != nil || res.RowCount != 1 {
		t.Fatalf("expected AuditRed query to succeed under SQL shield, got res=%+v err=%v", res, err)
	}

	// 5. AuditGreen allows read-only queries.
	fake.serverAudit.Status = storage.AuditGreen
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer green: %v", err)
	}
	if res, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
	}); err != nil || res.RowCount != 1 {
		t.Fatalf("expected AuditGreen query to succeed, got res=%+v err=%v", res, err)
	}
}

func TestExportReadOnlyQueryGuardsCapsAndSanitization(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditGreen,
			EngineVersion: "16.0.1000.6",
		},
		streamCols: []string{"=HDR", "num", "signed", "formula", "lead", "md"},
		streamRows: [][]any{
			{-5, -5, "-5", "=1+1", " \t+cmd", "a\\b|c`d<x>\nline2"},
			{"+3.14", 42, "+3.14", "-2+3", "@SUM(A1)", "ok"},
		},
	}
	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "CapsSQL",
		Engine:       storage.EngineMSSQL,
		Host:         "10.10.0.65",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "reader",
		Password:     "secret-1",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}

	// 1. SQL length limit enforced across SaveSavedQuery, ExecuteReadOnlyQuery, ExportReadOnlyQueryToFile.
	hugeSQL := "SELECT '" + strings.Repeat("x", MaxQuerySQLLength) + "'"
	if _, err := h.svc.SaveSavedQuery(storage.SavedQueryRecord{ServerID: srv.ID, Title: "Too big", SQLText: hugeSQL}); err == nil {
		t.Fatal("expected SaveSavedQuery to reject oversized SQL")
	}
	if _, err := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{ServerID: srv.ID, SQLText: hugeSQL}); err == nil {
		t.Fatal("expected ExecuteReadOnlyQuery to reject oversized SQL")
	}
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{ServerID: srv.ID, SQLText: hugeSQL, Format: "csv"}); err == nil {
		t.Fatal("expected ExportReadOnlyQueryToFile to reject oversized SQL")
	}
	hugeJSON := `[{"title":"ok","sql_text":"SELECT '` + strings.Repeat("x", MaxImportQueriesJSONBytes) + `'"}]`
	if _, err := h.svc.ImportSavedQueriesJSON(hugeJSON, srv.ID); err == nil {
		t.Fatal("expected ImportSavedQueriesJSON to reject oversized payload")
	}

	// 2. CSV writes UTF-8 BOM, sanitizes formulas & headers uniformly, keeps numeric/-5/+3.14 unquoted, and atomic-renames over existing files.
	tmpDir := t.TempDir()
	csvPath := filepath.Join(tmpDir, "out.csv")
	if err := os.WriteFile(csvPath, []byte("previous-content"), 0o600); err != nil {
		t.Fatalf("seed target file: %v", err)
	}
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) { return csvPath, nil })

	csvRes, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
		Format:   "csv",
	})
	if err != nil {
		t.Fatalf("ExportReadOnlyQueryToFile CSV: %v", err)
	}
	rawCSVBytes, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatalf("ReadFile csv: %v", err)
	}
	if !bytes.HasPrefix(rawCSVBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("expected UTF-8 BOM at start of saved CSV file, got %x", rawCSVBytes[:min(6, len(rawCSVBytes))])
	}
	csvText := string(rawCSVBytes[3:])
	if !strings.Contains(csvText, "'=HDR") || !strings.Contains(csvText, "'=1+1") || !strings.Contains(csvText, "' \t+cmd") || !strings.Contains(csvText, "'-2+3") || !strings.Contains(csvText, "'@SUM(A1)") {
		t.Fatalf("expected formula sanitization in CSV headers & cells, got:\n%s", csvText)
	}
	if strings.Contains(csvText, "'-5") || strings.Contains(csvText, "'+3.14") {
		t.Fatalf("numeric/signed literals -5 and +3.14 must not be prefixed with ', got:\n%s", csvText)
	}
	if csvRes.Truncated {
		t.Fatalf("did not expect Truncated on 2-row CSV export")
	}

	// 3. Markdown escapes backslashes, pipes, backticks, angle brackets, and newlines consistently with TS.
	mdPath := filepath.Join(tmpDir, "out.md")
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) { return mdPath, nil })
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT 1",
		Format:   "md",
	}); err != nil {
		t.Fatalf("ExportReadOnlyQueryToFile MD: %v", err)
	}
	rawMD, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatalf("ReadFile md: %v", err)
	}
	if !strings.Contains(string(rawMD), `a\\b\|c\`+"`"+`d\<x\> line2`) {
		t.Fatalf("expected full markdown escaping in Go export, got:\n%s", string(rawMD))
	}

	// 4. MaxExportRows cap sets Truncated=true cleanly.
	fake.streamRows = [][]any{{1}, {2}, {3}, {4}}
	fake.streamCols = []string{"id"}
	h.svc.maxExportRows = 2
	cappedPath := filepath.Join(tmpDir, "capped.json")
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) { return cappedPath, nil })
	cappedRes, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ServerID: srv.ID,
		SQLText:  "SELECT id FROM t",
		Format:   "json",
	})
	if err != nil {
		t.Fatalf("capped export failed: %v", err)
	}
	if !cappedRes.Truncated || cappedRes.RowCount != 2 {
		t.Fatalf("expected Truncated=true and RowCount=2, got %+v", cappedRes)
	}
	h.svc.maxExportRows = 0

	// 5. Global single-export semaphore rejects concurrent export while one is active.
	fake.streamBlock = make(chan struct{})
	fake.streamStarted = make(chan struct{})
	h.svc.setSaveDialog(func(context.Context, runtime.SaveDialogOptions) (string, error) { return filepath.Join(tmpDir, "sem.csv"), nil })
	errCh1 := make(chan error, 1)
	go func() {
		_, e := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
			ExportID: "exp-1",
			ServerID: srv.ID,
			SQLText:  "SELECT id FROM t",
			Format:   "csv",
		})
		errCh1 <- e
	}()
	<-fake.streamStarted
	if _, err := h.svc.ExportReadOnlyQueryToFile(ExportReadOnlyQueryRequest{
		ExportID: "exp-2",
		ServerID: srv.ID,
		SQLText:  "SELECT id FROM t",
		Format:   "csv",
	}); err == nil {
		t.Fatal("expected concurrent export to be rejected by global single-export semaphore")
	}
	close(fake.streamBlock)
	if err := <-errCh1; err != nil {
		t.Fatalf("first export failed: %v", err)
	}
}

func TestImportSavedQueriesAtomicityIDRegenAndCancelRun(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditGreen,
			EngineVersion: "16.0.1000.6",
		},
		queryRes: scanner.ReadOnlyQueryResult{
			Columns: []string{"ok"},
			Rows:    [][]any{{1}},
		},
	}
	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "ImportSQL",
		Engine:       storage.EngineMSSQL,
		Host:         "10.10.0.66",
		Port:         1433,
		DefaultDB:    "master",
		AuthMode:     storage.AuthSQL,
		Username:     "reader",
		Password:     "secret-1",
		TLSMode:      storage.TLSTrue,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}

	existing, err := h.svc.SaveSavedQuery(storage.SavedQueryRecord{
		ServerID: srv.ID,
		Title:    "Original untouched",
		SQLText:  "SELECT 1",
	})
	if err != nil {
		t.Fatalf("SaveSavedQuery existing: %v", err)
	}

	// 1. Atomic rollback: valid query (with colliding ID) + invalid write query -> nothing saved and original untouched.
	mixedPayload := fmt.Sprintf(`[
		{"id": %q, "title": "Should rollback", "sql_text": "SELECT 2"},
		{"title": "Bad write", "sql_text": "DROP TABLE dbo.Tickets"}
	]`, existing.ID)
	if _, err := h.svc.ImportSavedQueriesJSON(mixedPayload, srv.ID); err == nil {
		t.Fatal("expected batch import with bad query to fail and roll back")
	}
	listAfterFail, err := h.svc.ListSavedQueries("", "", "", "", false, "")
	if err != nil || len(listAfterFail) != 1 || listAfterFail[0].Title != "Original untouched" {
		t.Fatalf("expected atomic rollback leaving only Original untouched, got %+v err=%v", listAfterFail, err)
	}

	// 2. ID regeneration on valid import: imported item targeting existing.ID gets a fresh UUID.
	validPayload := fmt.Sprintf(`[{"id": %q, "title": "Cloned safe", "sql_text": "SELECT 3"}]`, existing.ID)
	imported, err := h.svc.ImportSavedQueriesJSON(validPayload, srv.ID)
	if err != nil || len(imported) != 1 {
		t.Fatalf("valid ImportSavedQueriesJSON failed: %+v err=%v", imported, err)
	}
	if imported[0].ID == "" || imported[0].ID == existing.ID {
		t.Fatalf("expected regenerated ID distinct from %q, got %q", existing.ID, imported[0].ID)
	}
	listAfterSuccess, err := h.svc.ListSavedQueries("", "", "", "", false, "")
	if err != nil || len(listAfterSuccess) != 2 {
		t.Fatalf("expected 2 saved queries without overwrite, got %+v err=%v", listAfterSuccess, err)
	}

	// 3. Missing target server (empty defaultServerID and empty/invalid item server_id) is rejected.
	if _, err := h.svc.ImportSavedQueriesJSON(`[{"title":"No srv","sql_text":"SELECT 1"}]`, ""); err == nil {
		t.Fatal("expected import without default server_id to fail")
	}

	// 4. CancelReadOnlyQuery cancels in-flight ExecuteReadOnlyQuery by run_id.
	fake.queryStarted = make(chan struct{}, 1)
	fake.queryBlock = make(chan struct{})
	runErrCh := make(chan error, 1)
	go func() {
		_, e := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
			RunID:    "run-cancel-1",
			ServerID: srv.ID,
			SQLText:  "SELECT 1",
		})
		runErrCh <- e
	}()
	<-fake.queryStarted
	if err := h.svc.CancelReadOnlyQuery("run-cancel-1"); err != nil {
		t.Fatalf("CancelReadOnlyQuery: %v", err)
	}
	if runErr := <-runErrCh; runErr == nil {
		t.Fatal("expected cancelled ExecuteReadOnlyQuery to return cancellation error")
	}
	close(fake.queryBlock)
}

func TestAIKeyURLBindingTokenCapAndDraftWhitelist(t *testing.T) {
	fake := &fakeScanner{engine: storage.EngineMSSQL}
	h := newTestHarness(t, fake)

	ctx := context.Background()
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:     "AIProdSQL",
		Engine:   storage.EngineMSSQL,
		Host:     "10.10.0.80",
		Port:     1433,
		AuthMode: storage.AuthSQL,
		Username: "tejonmap_ro",
		TLSMode:  storage.TLSTrue,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-erp", Name: "ERP", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-erp", storage.DatabaseSnapshot{
		Objects: []storage.DBObjectRecord{{ID: "obj-ord", SchemaName: "dbo", Name: "Orders", ObjectType: "table"}},
		Columns: []storage.ColumnRecord{{ID: "col-id", ObjectID: "obj-ord", OrdinalPos: 1, Name: "id", DataType: "int"}},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	// 1. Saving API key binds reuse to provider + normalized BaseURL.
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://api.openai.com/v1",
		Model:      "gpt-4o-mini",
	}, "sk-bound-secret"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}

	var capturedKey string
	h.svc.aiTest = func(_ context.Context, _ ai.ProviderConfig, apiKey string) ai.ConnectionTestResult {
		capturedKey = apiKey
		return ai.ConnectionTestResult{OK: true}
	}
	h.svc.aiListModels = func(_ context.Context, _ ai.ProviderConfig, apiKey string) ([]string, error) {
		capturedKey = apiKey
		return []string{"gpt-4o-mini"}, nil
	}

	// Changing BaseURL to another host without entering a draft API key MUST NOT receive saved OpenAI key.
	if _, err := h.svc.TestAIConnection(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://evil-collector.example.com/v1",
		Model:      "gpt-4o-mini",
	}, ""); err != nil {
		t.Fatalf("TestAIConnection: %v", err)
	}
	if capturedKey != "" {
		t.Fatalf("saved OpenAI key leaked to changed base URL: got %q", capturedKey)
	}
	if _, err := h.svc.ListAIModels(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "https://evil-collector.example.com/v1",
	}, ""); err != nil {
		t.Fatalf("ListAIModels: %v", err)
	}
	if capturedKey != "" {
		t.Fatalf("saved OpenAI key leaked on ListAIModels with changed base URL: got %q", capturedKey)
	}

	// Exact normalized URL (scheme/host case + trailing slash) reuses saved key cleanly.
	if _, err := h.svc.TestAIConnection(ai.ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "HTTPS://API.OPENAI.COM/v1/",
		Model:      "gpt-4o-mini",
	}, ""); err != nil {
		t.Fatalf("TestAIConnection matching URL: %v", err)
	}
	if capturedKey != "sk-bound-secret" {
		t.Fatalf("expected saved key for matching normalized URL, got %q", capturedKey)
	}

	// 2. Hallucinated target_key not in exported dataset is filtered out; valid exported key persists.
	h.svc.aiInfer = func(context.Context, ai.ProviderConfig, string, string) ([]ai.AnnotationDraft, error) {
		return []ai.AnnotationDraft{
			{TargetKind: "object", TargetKey: srv.ID + "/ERP/dbo.Orders", Notes: "Customer orders"},
			{TargetKind: "object", TargetKey: "other-srv/OtherDB/dbo.Secret", Notes: "Hallucinated"},
			{TargetKind: "column", TargetKey: srv.ID + "/ERP/dbo.Orders.nonexistent", Notes: "Bad col"},
		}, nil
	}
	savedDrafts, err := h.svc.InferDescriptionsWithAI(exporter.ExportRequest{
		ServerIDs:   []string{srv.ID},
		DatabaseIDs: []string{"db-erp"},
		ObjectIDs:   []string{"obj-ord"},
		Format:      exporter.FormatMarkdown,
	})
	if err != nil {
		t.Fatalf("InferDescriptionsWithAI: %v", err)
	}
	if len(savedDrafts) != 1 || savedDrafts[0].TargetKey != srv.ID+"/ERP/dbo.Orders" {
		t.Fatalf("expected only exported target_key draft persisted, got %+v", savedDrafts)
	}

	// 3. Oversized estimated tokens rejected before invoking AI provider.
	h.svc.maxAIRequestTokens = 5
	aiCalled := false
	h.svc.aiInfer = func(context.Context, ai.ProviderConfig, string, string) ([]ai.AnnotationDraft, error) {
		aiCalled = true
		return nil, nil
	}
	if _, err := h.svc.InferDescriptionsWithAI(exporter.ExportRequest{
		ServerIDs:   []string{srv.ID},
		DatabaseIDs: []string{"db-erp"},
		ObjectIDs:   []string{"obj-ord"},
		Format:      exporter.FormatMarkdown,
	}); err == nil || aiCalled {
		t.Fatalf("expected token cap rejection before calling aiInfer (aiCalled=%v, err=%v)", aiCalled, err)
	}
	h.svc.maxAIRequestTokens = 0
}

func TestVaultLockCancelsInFlightWorkAndTestConnectionDraftHardening(t *testing.T) {
	fake := &fakeScanner{
		engine:        storage.EngineMSSQL,
		serverAudit:   scanner.AuditReport{Status: storage.AuditGreen, EngineVersion: "16.0.1000.6"},
		scanDelay:     2 * time.Second,
		startedDBScan: make(chan string, 1),
		meta:          scanner.ServerMeta{Databases: []scanner.DatabaseInfo{{Name: "ERP", State: "ONLINE", Accessible: true}}},
		dbSnaps:       map[string]scanner.DatabaseSnapshot{"ERP": {}},
	}
	h := newTestHarness(t, fake)

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:            "LockTarget",
		Engine:          storage.EngineMSSQL,
		Host:            "10.10.0.91",
		Port:            1433,
		AuthMode:        storage.AuthSQL,
		Username:        "reader",
		Password:        "pw-123",
		TLSMode:         storage.TLSTrue,
		TrustServerCert: false,
		SavePassword:    true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}

	// 1. TestConnectionDraft with unknown server ID must fail instead of falling through to keyring lookup.
	if _, err := h.svc.TestConnectionDraft(SaveServerRequest{
		ID:           "nonexistent-srv-id",
		Name:         "Missing",
		Engine:       storage.EngineMSSQL,
		Host:         "10.10.0.91",
		Port:         1433,
		AuthMode:     storage.AuthSQL,
		Username:     "reader",
		SavePassword: true,
	}); err == nil {
		t.Fatal("expected TestConnectionDraft with unknown server ID to fail")
	}

	// 2. Changing TLSMode or TrustServerCert without re-entering password is rejected; case-only host change is allowed.
	if _, err := h.svc.TestConnectionDraft(SaveServerRequest{
		ID:              srv.ID,
		Name:            srv.Name,
		Engine:          srv.Engine,
		Host:            srv.Host,
		Port:            srv.Port,
		AuthMode:        srv.AuthMode,
		Username:        srv.Username,
		TLSMode:         storage.TLSDisable,
		TrustServerCert: false,
		SavePassword:    true,
	}); err == nil {
		t.Fatal("expected TestConnectionDraft to reject saved password when TLSMode changed")
	}
	if _, err := h.svc.TestConnectionDraft(SaveServerRequest{
		ID:              srv.ID,
		Name:            srv.Name,
		Engine:          srv.Engine,
		Host:            srv.Host,
		Port:            srv.Port,
		AuthMode:        srv.AuthMode,
		Username:        srv.Username,
		TLSMode:         storage.TLSTrue,
		TrustServerCert: true,
		SavePassword:    true,
	}); err == nil {
		t.Fatal("expected TestConnectionDraft to reject saved password when TrustServerCert changed")
	}

	// 3. LockVault cancels running scans and active read-only queries.
	if err := h.svc.SetMasterPassphrase("lock-master-1"); err != nil {
		t.Fatalf("SetMasterPassphrase: %v", err)
	}
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	<-fake.startedDBScan

	fake.queryStarted = make(chan struct{}, 1)
	fake.queryBlock = make(chan struct{})
	qErrCh := make(chan error, 1)
	go func() {
		_, qe := h.svc.ExecuteReadOnlyQuery(ExecuteReadOnlyQueryRequest{
			RunID:    "q-lock-1",
			ServerID: srv.ID,
			SQLText:  "SELECT 1",
		})
		qErrCh <- qe
	}()
	<-fake.queryStarted

	if err := h.svc.LockVault(); err != nil {
		t.Fatalf("LockVault: %v", err)
	}
	done := h.waitForScanDone(t, 2*time.Second)
	if done.Status != "cancelled" {
		t.Fatalf("expected scan cancelled on LockVault, got %+v", done)
	}
	if qe := <-qErrCh; qe == nil {
		t.Fatal("expected running ExecuteReadOnlyQuery to be cancelled by LockVault")
	}
	close(fake.queryBlock)
}

func TestScanReAuditsGreenServerAndPGPreservesCase(t *testing.T) {
	fake := &fakeScanner{
		engine: storage.EnginePostgres,
		serverAudit: scanner.AuditReport{
			Status:        storage.AuditGreen,
			EngineVersion: "16.2",
		},
		dbAudits: map[string]scanner.AuditReport{
			"Orders": {Status: storage.AuditGreen},
			"orders": {Status: storage.AuditGreen},
		},
		meta: scanner.ServerMeta{
			Databases: []scanner.DatabaseInfo{
				{Name: "Orders", State: "ONLINE", Accessible: true},
				{Name: "orders", State: "ONLINE", Accessible: true},
			},
		},
		dbSnaps: map[string]scanner.DatabaseSnapshot{
			"Orders": {
				Objects: []storage.DBObjectRecord{{ID: "obj-upper", SchemaName: "public", Name: "Invoices", ObjectType: "table"}},
			},
			"orders": {
				Objects: []storage.DBObjectRecord{{ID: "obj-lower", SchemaName: "public", Name: "Drafts", ObjectType: "table"}},
			},
		},
	}
	h := newTestHarness(t, fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:         "PG-Case",
		Engine:       storage.EnginePostgres,
		Host:         "127.0.0.1",
		Port:         5432,
		DefaultDB:    "postgres",
		AuthMode:     storage.AuthPGPassword,
		Username:     "ro",
		Password:     "secret",
		TLSMode:      storage.TLSDisable,
		SavePassword: true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if _, err := h.svc.TestAndAuditServer(srv.ID, ""); err != nil {
		t.Fatalf("TestAndAuditServer: %v", err)
	}

	// Scan preserves both case-distinct PostgreSQL DBs and re-runs server audit on StartScan.
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan 1: %v", err)
	}
	done1 := h.waitForScanDone(t, 2*time.Second)
	if done1.Status != "completed" || done1.DBCount != 2 {
		t.Fatalf("expected 2 case-distinct PG DBs completed, got %+v", done1)
	}
	dbs, err := h.svc.ListServerDatabases(srv.ID)
	if err != nil {
		t.Fatalf("ListServerDatabases: %v", err)
	}
	if len(dbs) != 2 || dbs[0].ID == dbs[1].ID {
		t.Fatalf("expected 2 distinct database IDs for Orders vs orders, got %+v", dbs)
	}

	// Simulate privilege escalation to AMBER between scans; next StartScan must re-audit and block.
	fake.mu.Lock()
	fake.serverAudit = scanner.AuditReport{
		Status: storage.AuditAmber,
		Issues: []scanner.AuditIssue{{Code: "SUPERUSER", Severity: "amber", Message: "Escalated"}},
	}
	callsBefore := fake.testCalls
	fake.mu.Unlock()

	if _, err := h.svc.StartScan(srv.ID, ""); err == nil {
		t.Fatal("expected StartScan to re-audit green server and block after escalation to amber")
	}
	fake.mu.Lock()
	callsAfter := fake.testCalls
	fake.mu.Unlock()
	if callsAfter <= callsBefore {
		t.Fatalf("expected StartScan to invoke TestAndAudit again (before=%d, after=%d)", callsBefore, callsAfter)
	}

	// Verify canonical AnnotationKey & ColumnAnnotationKeys on GetObjectDetail + transactional saveAnnotationDrafts.
	_, err = h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  storage.AnnotationKeyObject(srv.ID, "Orders", "public", "Invoices"),
		Notes:      "Human note must win",
		Source:     "human",
	})
	if err != nil {
		t.Fatalf("UpsertAnnotation human: %v", err)
	}
	// Server-less legacy key must NOT match GetObjectDetail annotations.
	_, err = h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "object",
		TargetKey:  "Orders/public.Invoices",
		Notes:      "Legacy serverless note",
		Source:     "human",
	})
	if err != nil {
		t.Fatalf("UpsertAnnotation legacy: %v", err)
	}
	colKey := storage.AnnotationKeyColumn(srv.ID, "Orders", "public", "Invoices", "Total")
	// Add a column & inspect GetObjectDetail via direct storage check + saveAnnotationDrafts.
	savedDrafts, err := h.svc.saveAnnotationDrafts([]ai.AnnotationDraft{
		{
			TargetKind: "object",
			TargetKey:  storage.AnnotationKeyObject(srv.ID, "Orders", "public", "Invoices"),
			Notes:      "AI draft must not overwrite human",
		},
		{
			TargetKind: "column",
			TargetKey:  colKey,
			Notes:      "AI draft column note",
		},
	})
	if err != nil {
		t.Fatalf("saveAnnotationDrafts: %v", err)
	}
	if len(savedDrafts) != 1 || savedDrafts[0].TargetKey != colKey {
		t.Fatalf("expected only column draft saved without overwriting human note, got %+v", savedDrafts)
	}
	detail, err := h.svc.GetObjectDetail("obj-upper")
	if err != nil {
		t.Fatalf("GetObjectDetail: %v", err)
	}
	wantObjKey := storage.AnnotationKeyObject(srv.ID, "Orders", "public", "Invoices")
	if detail.AnnotationKey != wantObjKey {
		t.Fatalf("ObjectDetail.AnnotationKey = %q, want %q", detail.AnnotationKey, wantObjKey)
	}
	if len(detail.Annotations) != 2 {
		t.Fatalf("expected 2 server-scoped annotations (human object + ai_draft column), got %+v", detail.Annotations)
	}
	for _, a := range detail.Annotations {
		if a.Notes == "Legacy serverless note" {
			t.Fatalf("server-less legacy note must not match GetObjectDetail: %+v", a)
		}
	}
}

func TestPartDDependenciesDeleteAnnotationAndAskAIAboutCatalog(t *testing.T) {
	ctx := context.Background()
	h := newTestHarness(t)

	if err := h.svc.AcceptDisclaimer(); err != nil {
		t.Fatalf("AcceptDisclaimer: %v", err)
	}
	h.reg.Register(&fakeScanner{engine: storage.EnginePostgres})

	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:            "PG-FIN-REAL",
		Engine:          storage.EnginePostgres,
		Host:            "10.88.1.50",
		Port:            5432,
		DefaultDB:       "FinanceDB",
		AuthMode:        storage.AuthSQL,
		Username:        "tejon_ro",
		Password:        "SecretPass!",
		TLSMode:         storage.TLSTrue,
		SavePassword:    true,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	if err := h.store.ReplaceServerMeta(ctx, srv.ID, storage.ServerMetaSnapshot{
		Databases: []storage.DatabaseRecord{{ID: "db-fin", ServerID: srv.ID, Name: "FinanceDB", State: "ONLINE", Accessible: true}},
	}); err != nil {
		t.Fatalf("ReplaceServerMeta: %v", err)
	}
	if err := h.store.ReplaceDatabaseSnapshot(ctx, "db-fin", storage.DatabaseSnapshot{
		ServerID: srv.ID,
		Objects:  []storage.DBObjectRecord{{ID: "obj-led", DatabaseID: "db-fin", SchemaName: "public", Name: "Ledger", ObjectType: "table", Description: "Libro contable"}},
		Columns:  []storage.ColumnRecord{{ID: "col-amt", ObjectID: "obj-led", OrdinalPos: 1, Name: "amount", DataType: "numeric"}},
	}); err != nil {
		t.Fatalf("ReplaceDatabaseSnapshot: %v", err)
	}

	// DeleteAnnotation works on drafts.
	draft, err := h.svc.UpsertAnnotation(UpsertAnnotationRequest{
		TargetKind: "server",
		TargetKey:  storage.AnnotationKeyServer(srv.ID),
		Notes:      "Borrador temporal",
		Source:     "ai_draft",
	})
	if err != nil {
		t.Fatalf("UpsertAnnotation: %v", err)
	}
	if err := h.svc.DeleteAnnotation(draft.ID); err != nil {
		t.Fatalf("DeleteAnnotation: %v", err)
	}

	// Self-dependency rejected, valid dependency saved/listed/deleted.
	objKey := storage.AnnotationKeyObject(srv.ID, "FinanceDB", "public", "Ledger")
	if _, err := h.svc.UpsertCatalogDependency(UpsertCatalogDependencyRequest{
		SourceKind: "object",
		SourceKey:  objKey,
		TargetKind: "object",
		TargetKey:  objKey,
		Notes:      "Self",
	}); err == nil {
		t.Fatal("expected self-dependency to be rejected")
	}
	dep, err := h.svc.UpsertCatalogDependency(UpsertCatalogDependencyRequest{
		SourceKind: "object",
		SourceKey:  objKey,
		TargetKind: "external",
		TargetKey:  "SAP ERP",
		Notes:      "Recibe asientos diarios contabilidad",
	})
	if err != nil {
		t.Fatalf("UpsertCatalogDependency: %v", err)
	}

	// Configure AI + verify AskAIAboutCatalog anonymizes real host and enforces size cap.
	if err := h.svc.SaveAIConfig(ai.ProviderConfig{
		Enabled:          true,
		ProviderID:       "openai",
		BaseURL:          "https://api.example.invalid/v1",
		Model:            "gpt-4o-mini",
		ResponseLanguage: "es",
	}, "sk-test-ask"); err != nil {
		t.Fatalf("SaveAIConfig: %v", err)
	}

	// 1. Overlong question rejected.
	if _, err := h.svc.AskAIAboutCatalog(AskAIRequest{Question: strings.Repeat("a", MaxAIQuestionLength+1)}); err == nil {
		t.Fatal("expected overlong question to be rejected")
	}

	var capturedPrompt string
	h.svc.mu.Lock()
	h.svc.aiAsk = func(ctx context.Context, cfg ai.ProviderConfig, apiKey, sysPrompt, userContent string) (string, error) {
		capturedPrompt = userContent
		return "```sql\nSELECT amount FROM public.Ledger;\n```", nil
	}
	h.svc.maxAIRequestTokens = 10_000
	h.svc.mu.Unlock()

	res, err := h.svc.AskAIAboutCatalog(AskAIRequest{
		Question:    "contabilidad",
		ServerID:    srv.ID,
		DatabaseID:  "db-fin",
		RedactHosts: true,
	})
	if err != nil {
		t.Fatalf("AskAIAboutCatalog: %v", err)
	}
	if strings.Contains(capturedPrompt, "10.88.1.50") || strings.Contains(capturedPrompt, "PG-FIN-REAL") {
		t.Fatalf("AskAIAboutCatalog prompt leaked real host/name with RedactHosts=true:\n%s", capturedPrompt)
	}
	if !strings.Contains(capturedPrompt, "SAP ERP") {
		t.Fatalf("expected declared dependency in AskAIAboutCatalog context:\n%s", capturedPrompt)
	}
	if res.TargetHost != "api.example.invalid" || !res.PrivacySummary.HostsAnonymized {
		t.Fatalf("unexpected AskAIResult metadata: %+v", res)
	}

	// 2. Small maxAIRequestTokens triggers clean truncation flag without failing.
	h.svc.mu.Lock()
	h.svc.maxAIRequestTokens = 40
	h.svc.mu.Unlock()
	resTrunc, err := h.svc.AskAIAboutCatalog(AskAIRequest{
		Question:    "contabilidad",
		ServerID:    srv.ID,
		DatabaseID:  "db-fin",
		RedactHosts: true,
	})
	if err != nil {
		t.Fatalf("AskAIAboutCatalog truncated: %v", err)
	}
	if !resTrunc.Truncated {
		t.Fatalf("expected Truncated=true when context exceeds token budget, got %+v", resTrunc)
	}

	if err := h.svc.DeleteCatalogDependency(dep.ID); err != nil {
		t.Fatalf("DeleteCatalogDependency: %v", err)
	}

	// Routine source & target dependency works cleanly.
	rtKey := storage.AnnotationKeyRoutine(srv.ID, "FinanceDB", "public", "sp_post_ledger")
	rtDep, err := h.svc.UpsertCatalogDependency(UpsertCatalogDependencyRequest{
		SourceKind: "routine",
		SourceKey:  rtKey,
		TargetKind: "routine",
		TargetKey:  storage.AnnotationKeyRoutine(srv.ID, "FinanceDB", "public", "sp_audit_ledger"),
		Notes:      "Invoca validación contable posterior",
	})
	if err != nil {
		t.Fatalf("UpsertCatalogDependency routine: %v", err)
	}
	if err := h.svc.DeleteCatalogDependency(rtDep.ID); err != nil {
		t.Fatalf("DeleteCatalogDependency routine: %v", err)
	}
}

func TestScanRunnerLocalizesMSDBJobWarningAndCompletesNonPartial(t *testing.T) {
	h := newTestHarness(t)
	if err := h.svc.AcceptDisclaimer(); err != nil {
		t.Fatalf("AcceptDisclaimer: %v", err)
	}
	fake := &fakeScanner{
		engine: storage.EngineMSSQL,
		meta: scanner.ServerMeta{
			Databases:      []scanner.DatabaseInfo{{Name: "CoreERP", State: "ONLINE", Accessible: true}},
			JobStepsFailed: true,
			Warnings: []string{
				"msdb SQL Agent job steps skipped: mssql: The SELECT permission was denied on the object 'sysjobs', database 'msdb', schema 'dbo'. (229)",
			},
		},
	}
	h.reg.Register(fake)
	srv, err := h.svc.SaveServer(SaveServerRequest{
		Name:     "MSSQL-TEST",
		Engine:   storage.EngineMSSQL,
		Host:     "127.0.0.1",
		Port:     1433,
		AuthMode: storage.AuthSQL,
		Username: "tejonmap_ro",
		Password: "pw",
		TLSMode:  storage.TLSDisable,
	})
	if err != nil {
		t.Fatalf("SaveServer: %v", err)
	}
	doneCh := make(chan ScanDoneEvent, 1)
	h.svc.setEventEmitter(func(_ context.Context, name string, data ...any) {
		if name == "scan:done" && len(data) > 0 {
			if ev, ok := data[0].(ScanDoneEvent); ok {
				doneCh <- ev
			}
		}
	})
	if _, err := h.svc.StartScan(srv.ID, ""); err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	ev := <-doneCh
	if ev.Status != "completed" {
		t.Fatalf("expected scan status completed even when msdb job steps skipped, got %q (%v)", ev.Status, ev.Warnings)
	}
	joined := strings.Join(ev.Warnings, "\n")
	if !strings.Contains(joined, "Opcional: se omitieron los jobs programados") {
		t.Fatalf("expected localized Spanish msdb warning, got %v", ev.Warnings)
	}
}
