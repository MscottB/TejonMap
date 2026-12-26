package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/zalando/go-keyring"

	"tejonmap/internal/buildinfo"
	"tejonmap/internal/logbook"
	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
	"tejonmap/internal/updater"
)

const (
	// CurrentEULAVersion identifies the active Inkun Software commercial EULA revision.
	CurrentEULAVersion        = "2026-12-inkun-v1"
	settingDisclaimerAccepted = "disclaimer_accepted"
	settingAIConfig           = "ai_provider_config"
	settingAIKeyBoundURLs     = "ai_key_bound_urls"
	settingUILocale           = "ui_locale"
	settingAutoCheckUpdates   = "auto_check_updates"
	defaultScanThrottleDelay  = 50 * time.Millisecond
	defaultAuditTimeout       = 30 * time.Second
	activeWorkShutdownTimeout = 5 * time.Second
)

type disclaimerSetting struct {
	Accepted     bool   `json:"accepted"`
	AcceptedAt   string `json:"accepted_at"`
	EULAVersion  string `json:"eula_version,omitempty"`
	PendingAudit bool   `json:"pending_audit,omitempty"`
}

type activeScan struct {
	cancel       context.CancelFunc
	done         chan struct{}
	pauseMu      sync.Mutex
	paused       bool
	resumeCh     chan struct{}
	lastProgress ScanProgressEvent
}

func (a *activeScan) pause() bool {
	if a == nil {
		return false
	}
	a.pauseMu.Lock()
	defer a.pauseMu.Unlock()
	if a.paused {
		return false
	}
	a.paused = true
	a.resumeCh = make(chan struct{})
	return true
}

func (a *activeScan) resume() bool {
	if a == nil {
		return false
	}
	a.pauseMu.Lock()
	defer a.pauseMu.Unlock()
	if !a.paused {
		return false
	}
	a.paused = false
	if a.resumeCh != nil {
		close(a.resumeCh)
		a.resumeCh = nil
	}
	return true
}

func (a *activeScan) waitIfPaused(ctx context.Context) error {
	return a.waitIfPausedWithHook(ctx, nil)
}

func (a *activeScan) waitIfPausedWithHook(ctx context.Context, onPaused func()) error {
	if a == nil {
		return ctx.Err()
	}
	for {
		a.pauseMu.Lock()
		paused := a.paused
		ch := a.resumeCh
		a.pauseMu.Unlock()
		if !paused || ch == nil {
			return ctx.Err()
		}
		if onPaused != nil {
			onPaused()
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (a *activeScan) setLastProgress(evt ScanProgressEvent) {
	if a == nil {
		return
	}
	a.pauseMu.Lock()
	a.lastProgress = evt
	a.pauseMu.Unlock()
}

func (a *activeScan) snapshotLastProgress() ScanProgressEvent {
	if a == nil {
		return ScanProgressEvent{}
	}
	a.pauseMu.Lock()
	defer a.pauseMu.Unlock()
	return a.lastProgress
}

// Service exposes TejonMap's local vault, server registry, scan orchestrator,
// graph builder, catalog explorer, AI context exporter, and bundle sync to Wails.
type Service struct {
	ctx                context.Context
	storeMu            sync.RWMutex
	rootStore          *storage.Store
	activeWSID         string
	activeWSStore      *storage.Store
	vault              *secrets.Vault
	registry           *scanner.Registry
	policyProvider     policy.Provider
	emitter            EventEmitter
	saveDialog         SaveFileDialogFunc
	openDialog         OpenFileDialogFunc
	aiInfer            AIInferFunc
	aiAsk              AIAskFunc
	aiTest             AITestFunc
	aiListModels       AIListModelsFunc
	now                func() time.Time
	scanThrottleDelay  time.Duration

	mu                            sync.Mutex
	hasUnsavedChanges             atomic.Bool
	rotationInProgress            bool
	rotationBeforeWSReencryptHook func(string) error
	activeScans                   map[string]*activeScan
	activeQueries      map[string]context.CancelFunc
	activeQueryExports map[string]context.CancelFunc
	adHocCacheMu       sync.Mutex
	adHocCache         map[adHocAuditCacheKey]adHocAuditCacheEntry
	exportSem          chan struct{}
	maxExportRows      int64
	maxExportBytes     int64
	maxAIRequestTokens int
	selectedBundlePath string
	locale             string

	logbookMu            sync.Mutex
	logbookEpoch         uint64
	logbookCache         *cachedLogbookIndex
	logbookDatasetLoader func(context.Context) (logbook.Dataset, error)

	accessMu    sync.Mutex
	accessEpoch uint64
	accessCache map[string]*cachedAccessContext

	reportMu            sync.Mutex
	reportCache         *cachedReportDataset
	reportDatasetBuilds atomic.Int64

	updaterClient       *updater.Client
	updateCancel        context.CancelFunc
	updateInFlight      bool
	lastRelease         *updater.ReleaseInfo
	launchUpdateFn      func(installerPath, tempDir, locale string, pid int, isInstalled bool) error
	quitAppFn           func()
	openBrowserFn       func(url string)
	detectInstallModeFn func() string
}

// NewService constructs a Wails-bindable application service.
func NewService(store *storage.Store, vault *secrets.Vault, registry *scanner.Registry) *Service {
	if store != nil {
		if err := store.MarkInterruptedScanRuns(context.Background()); err != nil {
			log.Printf("app: mark interrupted scan runs on init: %s", scanner.SanitizeSecrets(err.Error()))
		}
	}
	svc := &Service{
		rootStore:          store,
		activeWSID:         DefaultWorkspaceID,
		vault:              vault,
		registry:           registry,
		policyProvider:     policy.NewSystemProvider(),
		now:                time.Now,
		scanThrottleDelay:  defaultScanThrottleDelay,
		activeScans:        make(map[string]*activeScan),
		activeQueries:      make(map[string]context.CancelFunc),
		activeQueryExports: make(map[string]context.CancelFunc),
		adHocCache:         make(map[adHocAuditCacheKey]adHocAuditCacheEntry),
		exportSem:          make(chan struct{}, 1),
		updaterClient:      updater.NewClient(),
	}
	svc.initActiveWorkspace()
	return svc
}

// Startup records the Wails runtime context and marks any stale running scans as interrupted.
func (s *Service) Startup(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	markCtx := ctx
	if markCtx == nil {
		markCtx = context.Background()
	}
	if s.rootStore != nil {
		if err := s.rootStore.MarkInterruptedScanRuns(markCtx); err != nil {
			log.Printf("app: mark interrupted scan runs on startup: %s", scanner.SanitizeSecrets(err.Error()))
		}
	}
	if active := s.activeStore(); active != nil && active != s.rootStore {
		if err := active.MarkInterruptedScanRuns(markCtx); err != nil {
			log.Printf("app: mark interrupted workspace scan runs on startup: %s", scanner.SanitizeSecrets(err.Error()))
		}
	}
}

type activeScanSnapshot struct {
	serverID string
	cancel   context.CancelFunc
	done     chan struct{}
}

func (s *Service) trackActiveCancel(prefix string, cancel context.CancelFunc) func() {
	key := prefix + "-" + uuid.NewString()
	s.mu.Lock()
	if s.activeQueries == nil {
		s.activeQueries = make(map[string]context.CancelFunc)
	}
	s.activeQueries[key] = cancel
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.activeQueries, key)
		s.mu.Unlock()
	}
}

func (s *Service) snapshotAndCancelActiveWork() []activeScanSnapshot {
	s.mu.Lock()
	snaps := make([]activeScanSnapshot, 0, len(s.activeScans))
	for serverID, active := range s.activeScans {
		if active == nil {
			continue
		}
		snaps = append(snaps, activeScanSnapshot{
			serverID: serverID,
			cancel:   active.cancel,
			done:     active.done,
		})
	}
	s.mu.Unlock()

	for _, snap := range snaps {
		if snap.cancel != nil {
			snap.cancel()
		}
	}
	_ = s.CancelQueryExport("")
	_ = s.CancelReadOnlyQuery("")
	_ = s.CancelUpdateDownload()
	return snaps
}

func waitActiveScans(ctx context.Context, snaps []activeScanSnapshot, timeout time.Duration) []string {
	if len(snaps) == 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for i, snap := range snaps {
		if snap.done == nil {
			continue
		}
		select {
		case <-snap.done:
		case <-ctx.Done():
			return collectScanServerIDs(snaps[i:])
		case <-timer.C:
			return collectScanServerIDs(snaps[i:])
		}
	}
	return nil
}

func collectScanServerIDs(snaps []activeScanSnapshot) []string {
	ids := make([]string, 0, len(snaps))
	for _, snap := range snaps {
		if snap.serverID != "" {
			ids = append(ids, snap.serverID)
		}
	}
	return ids
}

// Shutdown cancels any in-flight scans and waits up to 5s for them to stop before returning.
func (s *Service) Shutdown(ctx context.Context) {
	s.clearLogbookCache()
	s.clearReportCache()
	snaps := s.snapshotAndCancelActiveWork()

	defer func() {
		s.clearLogbookCache()
		s.clearReportCache()
		s.storeMu.Lock()
		wsStore := s.activeWSStore
		s.activeWSStore = nil
		s.storeMu.Unlock()
		if wsStore != nil && wsStore != s.rootStore {
			_ = wsStore.Close()
		}
	}()

	_ = waitActiveScans(ctx, snaps, activeWorkShutdownTimeout)
}

func (s *Service) setEventEmitter(fn EventEmitter) {
	s.mu.Lock()
	s.emitter = fn
	s.mu.Unlock()
}

func (s *Service) setSaveDialog(fn SaveFileDialogFunc) {
	s.mu.Lock()
	s.saveDialog = fn
	s.mu.Unlock()
}

func (s *Service) setOpenDialog(fn OpenFileDialogFunc) {
	s.mu.Lock()
	s.openDialog = fn
	s.mu.Unlock()
}

func (s *Service) setAIInferFunc(fn AIInferFunc) {
	s.mu.Lock()
	s.aiInfer = fn
	s.mu.Unlock()
}

func (s *Service) setAITestFunc(fn AITestFunc) {
	s.mu.Lock()
	s.aiTest = fn
	s.mu.Unlock()
}

func (s *Service) setAIListModelsFunc(fn AIListModelsFunc) {
	s.mu.Lock()
	s.aiListModels = fn
	s.mu.Unlock()
}

func (s *Service) setPolicyProvider(p policy.Provider) {
	s.mu.Lock()
	s.policyProvider = p
	s.mu.Unlock()
}

func (s *Service) currentPolicy() policy.EnterprisePolicy {
	s.mu.Lock()
	provider := s.policyProvider
	s.mu.Unlock()
	if provider == nil {
		return policy.EnterprisePolicy{Source: policy.SourceNone}
	}
	return provider.Current()
}

func (s *Service) currentTime() time.Time {
	s.mu.Lock()
	nowFn := s.now
	s.mu.Unlock()
	if nowFn != nil {
		return nowFn().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) enforceStrictTLSPolicy(
	ctx context.Context,
	operation string,
	serverID string,
	serverName string,
	dbName string,
	tlsMode storage.TLSMode,
	trustCert bool,
) error {
	if !s.currentPolicy().RequireTLSStrict {
		return nil
	}
	if err := policy.ValidateStrictTLS(tlsMode, trustCert); err != nil {
		s.recordPolicyBlockedAction(ctx, operation, serverID, serverName, dbName, "require_tls_strict", err.Error(), map[string]any{
			"operation":         operation,
			"tls_mode":          string(tlsMode),
			"trust_server_cert": trustCert,
		})
		return errors.New(msg(s.currentLocale(), "policy.tls_strict_required"))
	}
	return nil
}

func (s *Service) emitEvent(name string, data ...any) {
	s.mu.Lock()
	emitter := s.emitter
	ctx := s.ctx
	s.mu.Unlock()

	if emitter != nil {
		emitter(ctx, name, data...)
		return
	}
	if ctx != nil {
		runtime.EventsEmit(ctx, name, data...)
	}
}

func (s *Service) baseContext() context.Context {
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func (s *Service) requireUnlocked() error {
	if s.vault == nil || !s.vault.IsUnlocked() {
		return secrets.ErrVaultLocked
	}
	return nil
}

// GetAppStatus reports disclaimer acceptance, vault lock state, build version, UI locale, and active workspace.
func (s *Service) GetAppStatus() (AppStatus, error) {
	bi := buildinfo.Current()
	wsID, wsName := s.activeWorkspaceMetaLocked(s.baseContext())
	st := AppStatus{
		EULAVersion:         CurrentEULAVersion,
		PassphraseEnabled:   s.vault != nil && s.vault.IsPassphraseEnabled(),
		VaultUnlocked:       s.vault != nil && s.vault.IsUnlocked(),
		AppVersion:          buildinfo.FormatDisplay(bi),
		GitCommit:           bi.Commit,
		BuildDate:           bi.BuildDate,
		Locale:              s.currentLocale(),
		ActiveWorkspaceID:   wsID,
		ActiveWorkspaceName: wsName,
		EnterprisePolicy:    s.currentPolicy(),
	}
	if s.rootStore == nil {
		return st, nil
	}
	raw, ok, err := s.rootStore.GetAppSetting(s.baseContext(), settingDisclaimerAccepted)
	if err != nil {
		return AppStatus{}, err
	}
	if ok && strings.TrimSpace(raw) != "" {
		var ds disclaimerSetting
		if err := json.Unmarshal([]byte(raw), &ds); err == nil {
			if ds.Accepted && ds.EULAVersion == CurrentEULAVersion {
				st.DisclaimerAccepted = true
				st.DisclaimerAcceptedAt = ds.AcceptedAt
			}
		}
	}
	return st, nil
}

// SetLocale persists and returns the normalized UI locale code (e.g. "es", "en").
func (s *Service) SetLocale(locale string) (string, error) {
	norm := NormalizeLocale(locale)
	s.mu.Lock()
	s.locale = norm
	s.mu.Unlock()
	if s.rootStore != nil {
		if err := s.rootStore.SetAppSetting(s.baseContext(), settingUILocale, norm); err != nil {
			return norm, err
		}
	}
	return norm, nil
}

func (s *Service) currentLocale() string {
	s.mu.Lock()
	cached := s.locale
	s.mu.Unlock()
	if cached != "" {
		return cached
	}
	if s.rootStore != nil {
		raw, ok, err := s.rootStore.GetAppSetting(s.baseContext(), settingUILocale)
		if err == nil && ok && strings.TrimSpace(raw) != "" {
			norm := NormalizeLocale(raw)
			s.mu.Lock()
			if s.locale == "" {
				s.locale = norm
			}
			s.mu.Unlock()
			return norm
		}
	}
	return defaultLocale
}

// AcceptDisclaimer persists the user's EULA acceptance timestamp and version,
// recording a security audit event immediately or deferring it via pending_audit while locked.
func (s *Service) AcceptDisclaimer() error {
	if s.rootStore == nil {
		return errors.New("root store is not initialized")
	}
	ctx := s.baseContext()
	ds := disclaimerSetting{
		Accepted:    true,
		AcceptedAt:  time.Now().UTC().Format(time.RFC3339),
		EULAVersion: CurrentEULAVersion,
	}
	if s.vault != nil && s.vault.IsUnlocked() {
		if err := s.recordDisclaimerAuditEvent(ctx, ds, false); err != nil {
			if !errors.Is(err, secrets.ErrVaultLocked) {
				return err
			}
			ds.PendingAudit = true
		}
	} else {
		ds.PendingAudit = true
	}
	return s.saveDisclaimerSetting(ctx, ds)
}

// UnlockVault unlocks the local DEK using the configured Argon2id passphrase,
// flushes any pending EULA acceptance audit record, and eagerly migrates any
// pre-v2.28.0 OS keyring credentials into the encrypted vault.
func (s *Service) tryBeginRotation() (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rotationInProgress {
		return nil, errors.New("key rotation already in progress")
	}
	s.rotationInProgress = true
	return func() {
		s.mu.Lock()
		s.rotationInProgress = false
		s.mu.Unlock()
	}, nil
}

func (s *Service) isRotationInProgress() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rotationInProgress
}

// setRotationBeforeWSReencryptHookForTest installs an optional hook invoked before each
// workspace store is re-encrypted during DEK rotation (used by crash-recovery tests).
func (s *Service) setRotationBeforeWSReencryptHookForTest(fn func(dbPath string) error) {
	s.mu.Lock()
	s.rotationBeforeWSReencryptHook = fn
	s.mu.Unlock()
}

func (s *Service) reencryptStoresAndBackups(ctx context.Context, stores []*storage.Store, forward func(string) (string, error)) error {
	s.mu.Lock()
	hook := s.rotationBeforeWSReencryptHook
	s.mu.Unlock()
	for _, st := range stores {
		if hook != nil {
			if err := hook(st.DBPath()); err != nil {
				return err
			}
		}
		if _, err := st.ReencryptAll(ctx, forward); err != nil {
			return fmt.Errorf("re-encrypt store %s: %w", st.DBPath(), err)
		}
		if err := st.Checkpoint(ctx); err != nil {
			return fmt.Errorf("checkpoint store %s: %w", st.DBPath(), err)
		}
		if dbPath := strings.TrimSpace(st.DBPath()); dbPath != "" {
			baks, globErr := filepath.Glob(dbPath + ".pre-migrate-*.bak")
			if globErr != nil {
				continue
			}
			for _, bakPath := range baks {
				if _, bErr := storage.ReencryptDBFile(ctx, bakPath, forward); bErr != nil {
					log.Printf("app: removing unreadable pre-migrate backup %s after DEK rotation error: %s", bakPath, scanner.SanitizeSecrets(bErr.Error()))
					_ = os.Remove(bakPath)
				}
			}
		}
	}
	return nil
}

func (s *Service) completePendingRotation(ctx context.Context) error {
	if s.vault == nil || !s.vault.IsRotationPending() {
		return nil
	}
	doneRot, err := s.tryBeginRotation()
	if err != nil {
		return err
	}
	defer doneRot()

	stores, closeExtra, err := s.openAllStoresForRotation(ctx)
	if err != nil {
		return fmt.Errorf("open stores to complete pending DEK rotation: %w", err)
	}
	defer closeExtra()

	return s.vault.CompletePendingRotation(func(forward func(string) (string, error)) error {
		return s.reencryptStoresAndBackups(ctx, stores, forward)
	})
}

func (s *Service) UnlockVault(pass string) error {
	if s.vault == nil {
		return errors.New("vault is not initialized")
	}
	if err := s.vault.Unlock(pass); err != nil {
		return err
	}
	ctx := s.baseContext()
	if s.vault.IsRotationPending() {
		if err := s.completePendingRotation(ctx); err != nil {
			return err
		}
		s.clearLogbookCache()
	}
	if err := s.flushPendingDisclaimerAudit(ctx); err != nil {
		return err
	}
	if err := s.migrateCredentialsToVault(ctx); err != nil {
		log.Printf("app: migrate legacy keyring credentials to vault: %s", scanner.SanitizeSecrets(err.Error()))
	}
	return nil
}

func (s *Service) saveDisclaimerSetting(ctx context.Context, ds disclaimerSetting) error {
	payload, err := json.Marshal(ds)
	if err != nil {
		return err
	}
	return s.rootStore.SetAppSetting(ctx, settingDisclaimerAccepted, string(payload))
}

func (s *Service) recordDisclaimerAuditEvent(ctx context.Context, ds disclaimerSetting, deferred bool) error {
	return s.recordAuditEvent(
		ctx,
		"disclaimer_accepted",
		"info",
		"",
		"",
		"",
		fmt.Sprintf("Accepted commercial EULA %s", ds.EULAVersion),
		map[string]any{
			"eula_version":          ds.EULAVersion,
			"accepted_at":           ds.AcceptedAt,
			"deferred_while_locked": deferred,
		},
	)
}

func (s *Service) flushPendingDisclaimerAudit(ctx context.Context) error {
	if s.rootStore == nil {
		return nil
	}
	raw, ok, err := s.rootStore.GetAppSetting(ctx, settingDisclaimerAccepted)
	if err != nil {
		return err
	}
	if !ok || strings.TrimSpace(raw) == "" {
		return nil
	}
	var ds disclaimerSetting
	if err := json.Unmarshal([]byte(raw), &ds); err != nil {
		return nil
	}
	if !ds.Accepted || ds.EULAVersion != CurrentEULAVersion || !ds.PendingAudit {
		return nil
	}
	if err := s.recordDisclaimerAuditEvent(ctx, ds, true); err != nil {
		return err
	}
	ds.PendingAudit = false
	return s.saveDisclaimerSetting(ctx, ds)
}

// SetMasterPassphrase rotates the local DEK, re-encrypts all SQLite workspace
// stores and stored vault credentials, protects the new DEK with an Argon2id
// passphrase, and migrates saved server passwords and AI API keys out of the OS keyring.
func (s *Service) SetMasterPassphrase(pass string) error {
	if s.vault == nil {
		return errors.New("vault is not initialized")
	}
	if pass == "" {
		return fmt.Errorf("%w: passphrase must not be empty", secrets.ErrInvalidPassphrase)
	}
	if !s.vault.IsUnlocked() {
		return secrets.ErrVaultLocked
	}
	if s.vault.IsPassphraseEnabled() {
		return errors.New("master passphrase is already enabled; use ChangeMasterPassphrase")
	}

	doneRot, err := s.tryBeginRotation()
	if err != nil {
		return err
	}
	defer doneRot()

	s.clearLogbookCache()
	snaps := s.snapshotAndCancelActiveWork()
	if timedOutIDs := waitActiveScans(context.Background(), snaps, activeWorkShutdownTimeout); len(timedOutIDs) > 0 {
		s.consumeSingleScanOverridesOnLockTimeout(timedOutIDs)
		return fmt.Errorf("cannot enable master passphrase while %d scan(s) are still stopping", len(timedOutIDs))
	}
	s.invalidateAdHocAuditCache("")

	ctx := s.baseContext()
	stores, closeExtra, err := s.openAllStoresForRotation(ctx)
	if err != nil {
		return err
	}
	defer closeExtra()

	reencrypt := func(forward, _ func(string) (string, error)) error {
		return s.reencryptStoresAndBackups(ctx, stores, forward)
	}

	passErr := s.vault.SetMasterPassphraseWithRotation(pass, reencrypt, nil)
	if passErr != nil && !s.vault.IsPassphraseEnabled() {
		return passErr
	}
	s.clearLogbookCache()
	migErr := s.migrateCredentialsToVault(ctx)
	return errors.Join(passErr, migErr)
}

func (s *Service) openAllStoresForRotation(ctx context.Context) ([]*storage.Store, func(), error) {
	seenPaths := make(map[string]struct{})
	stores := make([]*storage.Store, 0, 4)
	extra := make([]*storage.Store, 0, 2)
	closeExtra := func() {
		for _, st := range extra {
			_ = st.Close()
		}
	}
	normPath := func(p string) string {
		if strings.TrimSpace(p) == "" {
			return ""
		}
		return strings.ToLower(filepath.Clean(p))
	}
	register := func(st *storage.Store) {
		if st == nil {
			return
		}
		if key := normPath(st.DBPath()); key != "" {
			if _, dup := seenPaths[key]; dup {
				return
			}
			seenPaths[key] = struct{}{}
		}
		stores = append(stores, st)
	}
	openIfNew := func(label, dbPath string) error {
		key := normPath(dbPath)
		if key == "" {
			return nil
		}
		if _, dup := seenPaths[key]; dup {
			return nil
		}
		wsStore, err := storage.Open(dbPath, s.vault)
		if err != nil {
			return fmt.Errorf("open %s for DEK rotation: %w", label, err)
		}
		seenPaths[key] = struct{}{}
		stores = append(stores, wsStore)
		extra = append(extra, wsStore)
		return nil
	}

	if s.rootStore != nil {
		register(s.rootStore)
	}
	s.storeMu.RLock()
	activeStore := s.activeWSStore
	s.storeMu.RUnlock()
	if activeStore != nil && activeStore != s.rootStore {
		register(activeStore)
	}

	if s.rootStore != nil {
		entries, err := s.loadWorkspaceRegistry(ctx)
		if err != nil {
			closeExtra()
			return nil, func() {}, fmt.Errorf("load workspace registry for DEK rotation: %w", err)
		}
		for _, entry := range entries {
			if entry.ID == "" || entry.ID == DefaultWorkspaceID {
				continue
			}
			wsPath, pErr := s.workspaceDBPath(entry.ID)
			if pErr != nil {
				closeExtra()
				return nil, func() {}, fmt.Errorf("resolve workspace %s for DEK rotation: %w", entry.ID, pErr)
			}
			if _, statErr := os.Stat(wsPath); statErr != nil {
				if errors.Is(statErr, os.ErrNotExist) {
					continue
				}
				closeExtra()
				return nil, func() {}, fmt.Errorf("stat workspace %s for DEK rotation: %w", entry.ID, statErr)
			}
			if err := openIfNew("workspace "+entry.ID, wsPath); err != nil {
				closeExtra()
				return nil, func() {}, err
			}
		}
	}

	if appDir := strings.TrimSpace(s.vault.AppDir()); appDir != "" {
		wsDir := filepath.Join(appDir, "workspaces")
		dirEntries, err := os.ReadDir(wsDir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			closeExtra()
			return nil, func() {}, fmt.Errorf("scan workspaces directory for DEK rotation: %w", err)
		}
		for _, de := range dirEntries {
			if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".db") {
				continue
			}
			base := strings.TrimSuffix(de.Name(), filepath.Ext(de.Name()))
			if !validWorkspaceIDRe.MatchString(base) {
				continue
			}
			if err := openIfNew("workspace file "+de.Name(), filepath.Join(wsDir, de.Name())); err != nil {
				closeExtra()
				return nil, func() {}, err
			}
		}
	}
	return stores, closeExtra, nil
}

func (s *Service) collectCredentialMigrationTargets(ctx context.Context) ([]string, []string, []string) {
	seenKeys := make(map[string]struct{})
	serverKeys := make([]string, 0)
	issues := make([]string, 0)
	addServerKey := func(wsID, srvID string) {
		k := s.serverPasswordKeyForWS(wsID, srvID)
		if k == "" {
			return
		}
		if _, dup := seenKeys[k]; dup {
			return
		}
		seenKeys[k] = struct{}{}
		serverKeys = append(serverKeys, k)
	}
	collectWS := func(wsID string, st *storage.Store) {
		if srvs, err := st.ListServers(ctx); err != nil {
			issues = append(issues, fmt.Sprintf("workspace %s list servers: %v", wsID, err))
		} else {
			for _, srv := range srvs {
				addServerKey(wsID, srv.ID)
			}
		}
		if histIDs, err := st.ListHistoricalServerIDs(ctx); err != nil {
			issues = append(issues, fmt.Sprintf("workspace %s list historical servers: %v", wsID, err))
		} else {
			for _, id := range histIDs {
				addServerKey(wsID, id)
			}
		}
	}

	if s.rootStore != nil {
		collectWS(DefaultWorkspaceID, s.rootStore)
		s.storeMu.RLock()
		activeID := s.activeWSID
		activeStore := s.activeWSStore
		s.storeMu.RUnlock()
		if activeID != "" && activeID != DefaultWorkspaceID && activeStore != nil && activeStore != s.rootStore {
			collectWS(activeID, activeStore)
		}
		entries, err := s.loadWorkspaceRegistry(ctx)
		if err != nil {
			issues = append(issues, fmt.Sprintf("load workspace registry: %v", err))
		} else {
			for _, entry := range entries {
				if entry.ID == "" || entry.ID == DefaultWorkspaceID || entry.ID == activeID {
					continue
				}
				wsPath, pErr := s.workspaceDBPath(entry.ID)
				if pErr != nil {
					issues = append(issues, fmt.Sprintf("workspace %s invalid path: %v", entry.ID, pErr))
					continue
				}
				if _, statErr := os.Stat(wsPath); statErr != nil {
					if !errors.Is(statErr, os.ErrNotExist) {
						issues = append(issues, fmt.Sprintf("workspace %s stat error: %v", entry.ID, statErr))
					}
					continue
				}
				wsStore, openErr := storage.Open(wsPath, s.vault)
				if openErr != nil {
					issues = append(issues, fmt.Sprintf("workspace %s open failed: %v", entry.ID, openErr))
					continue
				}
				collectWS(entry.ID, wsStore)
				_ = wsStore.Close()
			}
		}
	}

	aiProviders := make([]string, 0, len(knownAIProviderIDs)+4)
	aiProviders = append(aiProviders, knownAIProviderIDs...)
	if cfg, err := s.loadAIProviderConfig(); err == nil && strings.TrimSpace(cfg.ProviderID) != "" {
		aiProviders = append(aiProviders, strings.TrimSpace(cfg.ProviderID))
	}
	if bindings, err := s.loadAIKeyBoundURLs(); err == nil {
		for pid := range bindings {
			if strings.TrimSpace(pid) != "" {
				aiProviders = append(aiProviders, strings.TrimSpace(pid))
			}
		}
	}
	return serverKeys, aiProviders, issues
}

func (s *Service) migrateCredentialsToVault(ctx context.Context) error {
	if s.vault == nil || !s.vault.IsPassphraseEnabled() || !s.vault.IsUnlocked() {
		return nil
	}
	serverKeys, aiProviders, issues := s.collectCredentialMigrationTargets(ctx)
	_, migErr := s.vault.MigrateCredentialsToVault(serverKeys, aiProviders)
	var issueErr error
	if len(issues) > 0 {
		issueErr = fmt.Errorf("%d workspace target(s) not migrated: %s", len(issues), strings.Join(issues, "; "))
	}
	return errors.Join(issueErr, migErr)
}

// LockVault cancels in-flight scans/exports/queries, waits briefly for scan cleanup/audit
// persistence to finish while the vault is still unlocked, and clears the in-memory DEK.
func (s *Service) LockVault() error {
	if s.vault == nil {
		return errors.New("vault is not initialized")
	}
	if !s.vault.IsPassphraseEnabled() {
		return errors.New("master passphrase is not enabled")
	}
	s.clearLogbookCache()
	s.clearReportCache()
	snaps := s.snapshotAndCancelActiveWork()
	if timedOutIDs := waitActiveScans(context.Background(), snaps, activeWorkShutdownTimeout); len(timedOutIDs) > 0 {
		s.consumeSingleScanOverridesOnLockTimeout(timedOutIDs)
	}
	s.invalidateAdHocAuditCache("")
	s.vault.Lock()
	s.hasUnsavedChanges.Store(false)
	s.clearLogbookCache()
	s.clearReportCache()
	return nil
}

// ChangeMasterPassphrase verifies currentPass and re-wraps the vault DEK with newPass.
// When master passphrase is not yet enabled, it delegates to SetMasterPassphrase so the DEK rotates.
func (s *Service) ChangeMasterPassphrase(currentPass, newPass string) error {
	if s.vault == nil {
		return errors.New("vault is not initialized")
	}
	if !s.vault.IsPassphraseEnabled() {
		return s.SetMasterPassphrase(newPass)
	}
	return s.vault.ChangeMasterPassphrase(currentPass, newPass)
}

// DisableMasterPassphrase verifies currentPass and removes master passphrase protection.
func (s *Service) DisableMasterPassphrase(currentPass string) error {
	if s.vault == nil {
		return errors.New("vault is not initialized")
	}
	return s.vault.DisableMasterPassphrase(currentPass)
}

func sameConnectionTarget(existing storage.ServerRecord, req SaveServerRequest) bool {
	existingTLS := existing.TLSMode
	if existingTLS == "" {
		existingTLS = storage.TLSTrue
	}
	reqTLS := req.TLSMode
	if reqTLS == "" {
		reqTLS = storage.TLSTrue
	}
	return existing.Engine == req.Engine &&
		strings.EqualFold(strings.TrimSpace(existing.Host), strings.TrimSpace(req.Host)) &&
		existing.Port == req.Port &&
		strings.EqualFold(strings.TrimSpace(existing.InstanceName), strings.TrimSpace(req.InstanceName)) &&
		existing.AuthMode == req.AuthMode &&
		strings.TrimSpace(existing.Username) == strings.TrimSpace(req.Username) &&
		existingTLS == reqTLS &&
		existing.TrustServerCert == req.TrustServerCert
}

func authModeUsesPassword(mode storage.AuthMode) bool {
	return mode == storage.AuthSQL || mode == storage.AuthPGPassword || mode == storage.AuthWindowsNTLM
}

// ListServers returns all registered servers without exposing passwords.
func (s *Service) ListServers() ([]ServerView, error) {
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	servers, err := st.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	dbs, err := st.ListAllDatabases(ctx)
	if err != nil {
		return nil, err
	}
	latestRuns, err := st.LatestScanRunByServer(ctx)
	if err != nil {
		return nil, err
	}
	srvEngineByID := make(map[string]storage.EngineKind, len(servers))
	for _, srv := range servers {
		srvEngineByID[srv.ID] = srv.Engine
	}
	dbCounts := make(map[string]int, len(servers))
	dbSizeTotals := make(map[string]float64, len(servers))
	dbUnmeasuredCounts := make(map[string]int, len(servers))
	for _, db := range dbs {
		dbCounts[db.ServerID]++
		if db.State != storage.DatabaseStateNotVisibleInLastScan && !isSystemDatabaseName(srvEngineByID[db.ServerID], db.Name) {
			if storage.IsDatabaseSizeMeasured(db.SizeMB, db.MetadataJSON) {
				if db.SizeMB > 0 {
					dbSizeTotals[db.ServerID] += db.SizeMB
				}
			} else {
				dbUnmeasuredCounts[db.ServerID]++
			}
		}
	}

	out := make([]ServerView, 0, len(servers))
	for _, srv := range servers {
		view := s.toServerView(srv, dbCounts[srv.ID])
		view.TotalSizeMB = storage.RoundStorageMB(dbSizeTotals[srv.ID])
		view.UnmeasuredDBCount = dbUnmeasuredCounts[srv.ID]
		if run, ok := latestRuns[srv.ID]; ok {
			view.LastScanFailedDBs = extractFailedDatabasesFromStatsJSON(run.StatsJSON)
		}
		out = append(out, view)
	}
	return out, nil
}

// SaveServer creates or updates a server record, keeping passwords strictly in the OS keyring.
func (s *Service) SaveServer(req SaveServerRequest) (ServerView, error) {
	if err := s.requireUnlocked(); err != nil {
		return ServerView{}, err
	}
	ctx := s.baseContext()

	name := strings.TrimSpace(req.Name)
	host := strings.TrimSpace(req.Host)
	if name == "" {
		return ServerView{}, errors.New("server name must not be empty")
	}
	if host == "" {
		return ServerView{}, errors.New("server host must not be empty")
	}
	if req.Engine == "" {
		return ServerView{}, errors.New("server engine must not be empty")
	}
	if req.AuthMode == "" {
		return ServerView{}, errors.New("server auth_mode must not be empty")
	}
	tlsMode := req.TLSMode
	if tlsMode == "" {
		tlsMode = storage.TLSTrue
	}

	id := strings.TrimSpace(req.ID)
	if err := s.enforceStrictTLSPolicy(ctx, "SaveServer", id, name, strings.TrimSpace(req.DefaultDB), tlsMode, req.TrustServerCert); err != nil {
		return ServerView{}, err
	}
	st := s.activeStore()
	var existing storage.ServerRecord
	isUpdate := false
	if id == "" {
		id = uuid.NewString()
	} else if prev, err := st.GetServer(ctx, id); err == nil {
		existing = prev
		isUpdate = true
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ServerView{}, err
	}

	instanceName := strings.TrimSpace(req.InstanceName)
	defaultDB := strings.TrimSpace(req.DefaultDB)
	username := strings.TrimSpace(req.Username)

	connectionChanged := isUpdate && (existing.Engine != req.Engine ||
		existing.Host != host ||
		existing.Port != req.Port ||
		existing.InstanceName != instanceName ||
		existing.DefaultDB != defaultDB ||
		existing.AuthMode != req.AuthMode ||
		existing.Username != username ||
		existing.TLSMode != tlsMode ||
		existing.TrustServerCert != req.TrustServerCert ||
		req.Password != "" ||
		(existing.SavePassword && !req.SavePassword))

	rec := storage.ServerRecord{
		ID:                 id,
		Name:               name,
		Engine:             req.Engine,
		EngineVersion:      existing.EngineVersion,
		EngineMajorVersion: existing.EngineMajorVersion,
		EngineEdition:      existing.EngineEdition,
		Host:               host,
		Port:               req.Port,
		InstanceName:       instanceName,
		DefaultDB:          defaultDB,
		AuthMode:           req.AuthMode,
		Username:           username,
		TLSMode:            tlsMode,
		TrustServerCert:    req.TrustServerCert,
		SavePassword:       req.SavePassword,
		LastAuditStatus:    existing.LastAuditStatus,
		LastAuditJSON:      existing.LastAuditJSON,
		LastScannedAt:      existing.LastScannedAt,
	}
	var clearedOverrideDetails map[string]any
	if isUpdate && !connectionChanged {
		// Never allow SaveServer to activate ROOverrideAllowed directly; only preserve existing state on metadata edits.
		copyServerROOverrideFields(&rec, existing)
	}
	if connectionChanged {
		rec.EngineVersion = ""
		rec.EngineMajorVersion = 0
		rec.EngineEdition = ""
		rec.LastAuditStatus = storage.AuditNone
		rec.LastAuditJSON = ""
		if effectiveROOverrideActive(existing, s.currentPolicy(), s.currentTime()) {
			clearedOverrideDetails = map[string]any{
				"source":               "connection_changed",
				"previous_mode":        existing.ROOverrideMode,
				"previous_ticket_id":   existing.ROOverrideTicket,
				"previous_accepted_at": existing.ROOverrideAcceptedAt,
				"previous_expires_at":  existing.ROOverrideExpiresAt,
			}
		}
		clearServerROOverrideFields(&rec)
	}

	if req.SavePassword && req.Password == "" && isUpdate && existing.SavePassword && !sameConnectionTarget(existing, req) && authModeUsesPassword(req.AuthMode) {
		return ServerView{}, errors.New(msg(s.currentLocale(), "server.password_reentry_required"))
	}

	if err := st.UpsertServer(ctx, rec); err != nil {
		return ServerView{}, err
	}

	pwKey := s.serverPasswordKey(rec.ID)
	var vaultErr error
	if req.SavePassword {
		if req.Password != "" {
			vaultErr = s.vault.SaveServerPassword(pwKey, req.Password)
		}
	} else {
		vaultErr = s.vault.DeleteServerPassword(pwKey)
	}
	if vaultErr != nil {
		if errors.Is(vaultErr, secrets.ErrPendingKeyringCleanup) {
			log.Printf("app: SaveServer(%s) pending keyring cleanup: %s", rec.ID, scanner.SanitizeSecrets(vaultErr.Error()))
		} else {
			if isUpdate {
				_ = st.UpsertServer(ctx, existing)
			} else {
				_ = st.DeleteServer(ctx, rec.ID)
			}
			if req.SavePassword {
				return ServerView{}, fmt.Errorf("save server password: %w", vaultErr)
			}
			return ServerView{}, fmt.Errorf("clear server password: %w", vaultErr)
		}
	}
	s.invalidateAdHocAuditCache(rec.ID)
	s.invalidateLogbookCache()
	if clearedOverrideDetails != nil {
		if err := s.recordAuditEvent(
			ctx,
			"amber_override_revoked_manual",
			"info",
			rec.ID,
			rec.Name,
			rec.DefaultDB,
			fmt.Sprintf("Cleared AMBER override after connection change for %s", rec.Name),
			clearedOverrideDetails,
		); err != nil {
			log.Printf("app: record amber_override_revoked_manual on SaveServer(%s): %s", rec.ID, scanner.SanitizeSecrets(err.Error()))
		}
	}
	return s.serverViewForRecord(ctx, st, rec)
}

// DeleteServer cancels any running scan, waits for it to finish, removes stored keyring credentials, and deletes the server.
func (s *Service) DeleteServer(id string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	s.mu.Lock()
	active := s.activeScans[id]
	s.mu.Unlock()
	if active != nil {
		if active.cancel != nil {
			active.cancel()
		}
		if active.done != nil {
			timer := time.NewTimer(5 * time.Second)
			select {
			case <-active.done:
				timer.Stop()
			case <-s.baseContext().Done():
				timer.Stop()
				return s.baseContext().Err()
			case <-timer.C:
				return fmt.Errorf("timed out waiting for active scan of server %s to stop", id)
			}
		}
	}
	if err := s.activeStore().DeleteServer(s.baseContext(), id); err != nil {
		return err
	}
	if trimmedID := strings.TrimSpace(id); trimmedID != "" {
		s.invalidateAdHocAuditCache(trimmedID)
	}
	s.invalidateLogbookCache()
	if err := s.vault.DeleteServerPassword(s.serverPasswordKey(id)); err != nil {
		return fmt.Errorf("delete server password: %w", err)
	}
	return nil
}

// DeleteDatabase explicitly removes one database (e.g. one marked NOT_VISIBLE_IN_LAST_SCAN) from the local catalog.
func (s *Service) DeleteDatabase(databaseID string) error {
	if err := s.requireUnlocked(); err != nil {
		return err
	}
	id := strings.TrimSpace(databaseID)
	if id == "" {
		return errors.New("database id must not be empty")
	}
	ctx := s.baseContext()
	if err := s.activeStore().DeleteDatabase(ctx, id); err != nil {
		return err
	}
	s.invalidateLogbookCache()
	return nil
}

// TestAndAuditServer verifies read-only permissions and persists the resulting AuditReport.
func (s *Service) TestAndAuditServer(id string, ephemeralPassword string) (scanner.AuditReport, error) {
	if err := s.requireUnlocked(); err != nil {
		return scanner.AuditReport{}, err
	}
	ctx := s.baseContext()
	st := s.activeStore()
	srv, err := st.GetServer(ctx, id)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	if err := s.enforceStrictTLSPolicy(ctx, "TestAndAuditServer", srv.ID, srv.Name, srv.DefaultDB, srv.TLSMode, srv.TrustServerCert); err != nil {
		return scanner.AuditReport{}, err
	}
	eng, ok := s.registry.Get(srv.Engine)
	if !ok {
		return scanner.AuditReport{}, fmt.Errorf("no scanner registered for engine %q", srv.Engine)
	}

	pw, err := s.resolveServerPassword(srv, ephemeralPassword)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	cfg := scanner.ServerConfigFromRecord(srv, pw, defaultAuditTimeout)
	auditCtx, cancel := context.WithTimeout(ctx, defaultAuditTimeout)
	defer cancel()
	untrack := s.trackActiveCancel("audit", cancel)
	defer untrack()
	report, err := eng.TestAndAudit(auditCtx, cfg)
	if err != nil {
		s.invalidateAdHocAuditCache(srv.ID)
		return scanner.AuditReport{}, errors.New(scanner.SanitizeSecrets(err.Error()))
	}
	report = sanitizeAuditReport(report)
	if prevDBAmber := extractPerDBAmberIssues(srv.LastAuditJSON); len(prevDBAmber) > 0 {
		report.Issues = mergeAuditIssues(report.Issues, prevDBAmber)
		report.Status = computeAuditStatusFromIssues(report.Issues)
	}

	reportBytes, err := json.Marshal(report)
	if err != nil {
		return scanner.AuditReport{}, err
	}
	srv.EngineVersion = report.EngineVersion
	srv.EngineMajorVersion = report.EngineMajorVersion
	srv.EngineEdition = report.EngineEdition
	srv.LastAuditStatus = report.Status
	srv.LastAuditJSON = string(reportBytes)
	if report.Status != storage.AuditAmber && hasAnyROOverrideState(srv) {
		clearServerROOverrideFields(&srv)
	}

	if err := st.UpsertServer(ctx, srv); err != nil {
		return scanner.AuditReport{}, err
	}
	s.invalidateAdHocAuditCache(srv.ID)
	auditSeverity := "warning"
	if report.Status == storage.AuditGreen {
		auditSeverity = "info"
	}
	issueCodes := make([]string, 0, len(report.Issues))
	for _, iss := range report.Issues {
		if code := strings.TrimSpace(iss.Code); code != "" {
			issueCodes = append(issueCodes, code)
		}
	}
	if err := s.recordAuditEvent(
		ctx,
		"preflight_audit",
		auditSeverity,
		srv.ID,
		srv.Name,
		srv.DefaultDB,
		fmt.Sprintf("Pre-flight audit status %s for %s", report.Status, srv.Name),
		map[string]any{
			"status":         string(report.Status),
			"engine":         string(srv.Engine),
			"engine_version": report.EngineVersion,
			"issue_count":    len(report.Issues),
			"issue_codes":    issueCodes,
		},
	); err != nil {
		return scanner.AuditReport{}, err
	}
	return report, nil
}

// TestConnectionDraft validates and runs an in-memory pre-flight test/audit without persisting changes.
func (s *Service) TestConnectionDraft(req SaveServerRequest) (scanner.AuditReport, error) {
	if err := s.requireUnlocked(); err != nil {
		return scanner.AuditReport{}, err
	}
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return scanner.AuditReport{}, errors.New("server host must not be empty")
	}
	if req.Engine == "" {
		return scanner.AuditReport{}, errors.New("server engine must not be empty")
	}
	if req.AuthMode == "" {
		return scanner.AuditReport{}, errors.New("server auth_mode must not be empty")
	}
	eng, ok := s.registry.Get(req.Engine)
	if !ok {
		return scanner.AuditReport{}, fmt.Errorf("no scanner registered for engine %q", req.Engine)
	}
	tlsMode := req.TLSMode
	if tlsMode == "" {
		tlsMode = storage.TLSTrue
	}
	id := strings.TrimSpace(req.ID)
	if err := s.enforceStrictTLSPolicy(s.baseContext(), "TestConnectionDraft", id, strings.TrimSpace(req.Name), strings.TrimSpace(req.DefaultDB), tlsMode, req.TrustServerCert); err != nil {
		return scanner.AuditReport{}, err
	}

	pw := req.Password
	if id != "" && pw == "" && req.SavePassword && s.vault != nil {
		existing, srvErr := s.activeStore().GetServer(s.baseContext(), id)
		if srvErr != nil {
			return scanner.AuditReport{}, fmt.Errorf("load server: %w", srvErr)
		}
		if !sameConnectionTarget(existing, req) {
			if existing.SavePassword && authModeUsesPassword(req.AuthMode) {
				return scanner.AuditReport{}, errors.New(msg(s.currentLocale(), "server.password_reentry_required"))
			}
		} else {
			savedPW, err := s.vault.GetServerPassword(s.serverPasswordKey(id))
			if err != nil && !errors.Is(err, keyring.ErrNotFound) {
				return scanner.AuditReport{}, fmt.Errorf("read saved server password: %w", err)
			}
			if err == nil {
				pw = savedPW
			}
		}
	}

	cfg := scanner.ServerConfig{
		ID:                id,
		Name:              strings.TrimSpace(req.Name),
		Engine:            req.Engine,
		Host:              host,
		Port:              req.Port,
		InstanceName:      strings.TrimSpace(req.InstanceName),
		DefaultDB:         strings.TrimSpace(req.DefaultDB),
		AuthMode:          req.AuthMode,
		Username:          strings.TrimSpace(req.Username),
		Password:          pw,
		TLSMode:           tlsMode,
		TrustServerCert:   req.TrustServerCert,
		ROOverrideAllowed: false,
		Timeout:           defaultAuditTimeout,
	}
	auditCtx, cancel := context.WithTimeout(s.baseContext(), defaultAuditTimeout)
	defer cancel()
	untrack := s.trackActiveCancel("audit", cancel)
	defer untrack()
	report, err := eng.TestAndAudit(auditCtx, cfg)
	if err != nil {
		return scanner.AuditReport{}, errors.New(scanner.SanitizeSecrets(err.Error()))
	}
	return sanitizeAuditReport(report), nil
}

const auditIssueScopeDBScan = "database_scan"

func sanitizeAuditReport(report scanner.AuditReport) scanner.AuditReport {
	out := report
	out.EngineVersion = scanner.SanitizeSecrets(report.EngineVersion)
	out.EngineEdition = scanner.SanitizeSecrets(report.EngineEdition)
	out.RecommendedROScript = scanner.SanitizeSecrets(report.RecommendedROScript)
	if report.Warnings != nil {
		out.Warnings = make([]string, len(report.Warnings))
		for i, w := range report.Warnings {
			out.Warnings[i] = scanner.SanitizeSecrets(w)
		}
	}
	if report.Issues != nil {
		out.Issues = make([]scanner.AuditIssue, len(report.Issues))
		for i, iss := range report.Issues {
			out.Issues[i] = scanner.AuditIssue{
				Code:     scanner.SanitizeSecrets(iss.Code),
				Severity: scanner.SanitizeSecrets(iss.Severity),
				Message:  scanner.SanitizeSecrets(iss.Message),
				Detail:   scanner.SanitizeSecrets(iss.Detail),
				Scope:    iss.Scope,
				Database: scanner.SanitizeSecrets(iss.Database),
			}
		}
	}
	return out
}

func computeAuditStatusFromIssues(issues []scanner.AuditIssue) storage.AuditStatus {
	hasRed := false
	for _, iss := range issues {
		if strings.EqualFold(strings.TrimSpace(iss.Severity), string(storage.AuditAmber)) {
			return storage.AuditAmber
		}
		if strings.EqualFold(strings.TrimSpace(iss.Severity), string(storage.AuditRed)) {
			hasRed = true
		}
	}
	if hasRed {
		return storage.AuditRed
	}
	return storage.AuditGreen
}

func extractPerDBAmberIssues(rawJSON string) []scanner.AuditIssue {
	if strings.TrimSpace(rawJSON) == "" {
		return nil
	}
	var rep scanner.AuditReport
	if err := json.Unmarshal([]byte(rawJSON), &rep); err != nil {
		return nil
	}
	var out []scanner.AuditIssue
	for _, iss := range rep.Issues {
		if iss.Scope == auditIssueScopeDBScan && strings.EqualFold(strings.TrimSpace(iss.Severity), string(storage.AuditAmber)) {
			out = append(out, iss)
		}
	}
	return out
}

func mergeAuditIssues(base, extra []scanner.AuditIssue) []scanner.AuditIssue {
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]scanner.AuditIssue, 0, len(base)+len(extra))
	add := func(iss scanner.AuditIssue) {
		key := strings.TrimSpace(iss.Code) + "|" + strings.TrimSpace(iss.Message)
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		out = append(out, iss)
	}
	for _, iss := range base {
		add(iss)
	}
	for _, iss := range extra {
		add(iss)
	}
	return out
}

// GetReadOnlyScript returns a least-privilege read-only setup script tailored to the server.
func (s *Service) GetReadOnlyScript(id string) (string, error) {
	if err := s.requireUnlocked(); err != nil {
		return "", err
	}
	srv, err := s.activeStore().GetServer(s.baseContext(), id)
	if err != nil {
		return "", err
	}
	eng, ok := s.registry.Get(srv.Engine)
	if !ok {
		return "", fmt.Errorf("no scanner registered for engine %q", srv.Engine)
	}

	var report scanner.AuditReport
	if strings.TrimSpace(srv.LastAuditJSON) != "" {
		_ = json.Unmarshal([]byte(srv.LastAuditJSON), &report)
	}
	report.EngineVersion = srv.EngineVersion
	report.EngineMajorVersion = srv.EngineMajorVersion
	report.EngineEdition = srv.EngineEdition
	report.Status = srv.LastAuditStatus

	cfg := scanner.ServerConfigFromRecord(srv, "", defaultAuditTimeout)
	return eng.GenerateReadOnlyScript(cfg, report), nil
}

func (s *Service) toServerView(srv storage.ServerRecord, dbCount int) ServerView {
	hasSaved := false
	if srv.SavePassword && s.vault != nil {
		if pw, err := s.vault.GetServerPassword(s.serverPasswordKey(srv.ID)); err == nil && pw != "" {
			hasSaved = true
		}
	}
	s.mu.Lock()
	_, scanning := s.activeScans[srv.ID]
	s.mu.Unlock()

	now := s.currentTime()
	pol := s.currentPolicy()
	overrideActive := effectiveROOverrideActive(srv, pol, now)
	overrideExpired := isROOverrideExpired(srv, now)

	return ServerView{
		ID:                   srv.ID,
		Name:                 srv.Name,
		Engine:               srv.Engine,
		EngineVersion:        srv.EngineVersion,
		EngineMajorVersion:   srv.EngineMajorVersion,
		EngineEdition:        srv.EngineEdition,
		Host:                 srv.Host,
		Port:                 srv.Port,
		InstanceName:         srv.InstanceName,
		DefaultDB:            srv.DefaultDB,
		AuthMode:             srv.AuthMode,
		Username:             srv.Username,
		TLSMode:              srv.TLSMode,
		TrustServerCert:      srv.TrustServerCert,
		SavePassword:         srv.SavePassword,
		HasSavedPassword:     hasSaved,
		ROOverrideAllowed:    overrideActive,
		ROOverrideMode:       srv.ROOverrideMode,
		ROOverrideExpiresAt:  srv.ROOverrideExpiresAt,
		ROOverrideReason:     srv.ROOverrideReason,
		ROOverrideTicket:     srv.ROOverrideTicket,
		ROOverrideActor:      srv.ROOverrideActor,
		ROOverrideAcceptedAt: srv.ROOverrideAcceptedAt,
		ROOverrideAuditCodes: parseROOverrideAuditCodes(srv.ROOverrideAuditCodes),
		ROOverrideExpired:    overrideExpired,
		LastAuditStatus:      srv.LastAuditStatus,
		LastAuditJSON:        srv.LastAuditJSON,
		LastScannedAt:        srv.LastScannedAt,
		DatabaseCount:        dbCount,
		Scanning:             scanning,
	}
}

func (s *Service) resolveServerPassword(srv storage.ServerRecord, ephemeral string) (string, error) {
	if ephemeral != "" {
		return ephemeral, nil
	}
	if !srv.SavePassword {
		return "", nil
	}
	pw, err := s.vault.GetServerPassword(s.serverPasswordKey(srv.ID))
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read saved server password: %w", err)
	}
	return pw, nil
}
