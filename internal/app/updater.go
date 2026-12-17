package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"tejonmap/internal/buildinfo"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/updater"
)

func (s *Service) getUpdaterClient() *updater.Client {
	s.mu.Lock()
	c := s.updaterClient
	if c == nil {
		c = updater.NewClient()
		s.updaterClient = c
	}
	s.mu.Unlock()
	return c
}

func (s *Service) currentInstallMode() string {
	s.mu.Lock()
	fn := s.detectInstallModeFn
	s.mu.Unlock()
	if fn != nil {
		return fn()
	}
	exePath, err := os.Executable()
	if err != nil {
		return updater.InstallModePortable
	}
	return updater.DetectInstallMode(exePath)
}

func (s *Service) hasActiveUpdateBlockingWork() bool {
	s.mu.Lock()
	busy := len(s.activeScans) > 0 || len(s.activeQueries) > 0 || len(s.activeQueryExports) > 0
	s.mu.Unlock()
	return busy
}

// GetUpdateSettings returns the current version, install mode, IT policy status,
// and whether automatic update checks on startup are enabled.
func (s *Service) GetUpdateSettings() (UpdateSettings, error) {
	bi := buildinfo.Current()
	pol := s.currentPolicy()
	client := s.getUpdaterClient()

	autoCheck := true
	if s.rootStore != nil {
		raw, ok, err := s.rootStore.GetAppSetting(s.baseContext(), settingAutoCheckUpdates)
		if err != nil {
			return UpdateSettings{}, err
		}
		if ok {
			trimmed := strings.ToLower(strings.TrimSpace(raw))
			if trimmed == "false" || trimmed == "0" {
				autoCheck = false
			} else if trimmed == "true" || trimmed == "1" {
				autoCheck = true
			}
		}
	}

	return UpdateSettings{
		AutoCheckUpdates: autoCheck,
		BlockedByPolicy:  pol.DisableUpdateChecks,
		CurrentVersion:   buildinfo.FormatDisplay(bi),
		InstallMode:      s.currentInstallMode(),
		RepoURL:          client.RepoReleasesURL(),
	}, nil
}

// SetAutoCheckUpdates persists the user's preference for silent update checks on startup.
func (s *Service) SetAutoCheckUpdates(enabled bool) (UpdateSettings, error) {
	if s.rootStore != nil {
		val := "false"
		if enabled {
			val = "true"
		}
		if err := s.rootStore.SetAppSetting(s.baseContext(), settingAutoCheckUpdates, val); err != nil {
			return UpdateSettings{}, err
		}
	}
	return s.GetUpdateSettings()
}

// CheckForUpdates queries GitHub Releases for the latest stable version unless blocked by IT policy.
func (s *Service) CheckForUpdates() (UpdateCheckResult, error) {
	loc := s.currentLocale()
	ctx := s.baseContext()
	if s.currentPolicy().DisableUpdateChecks {
		s.recordPolicyBlockedAction(ctx, "CheckForUpdates", "", "", "", "disable_update_checks", "enterprise policy disables update checks", map[string]any{
			"operation": "CheckForUpdates",
		})
		return UpdateCheckResult{}, errors.New(msg(loc, "policy.updates_disabled"))
	}

	bi := buildinfo.Current()
	displayVer := buildinfo.FormatDisplay(bi)
	client := s.getUpdaterClient()

	rel, err := client.CheckLatest(ctx, bi.Version, loc)
	if err != nil {
		return UpdateCheckResult{}, errors.New(msg(loc, "update.check_failed", err))
	}

	relCopy := rel
	s.mu.Lock()
	s.lastRelease = &relCopy
	s.mu.Unlock()

	return UpdateCheckResult{
		CurrentVersion:  displayVer,
		LatestVersion:   rel.LatestVersion,
		UpdateAvailable: rel.UpdateAvailable,
		ReleaseNotes:    rel.ReleaseNotes,
		ReleaseURL:      rel.ReleaseURL,
		PublishedAt:     rel.PublishedAt,
		InstallerName:   rel.InstallerName,
		InstallerSize:   rel.InstallerSize,
		InstallMode:     s.currentInstallMode(),
		CheckedAt:       s.currentTime().Format(time.RFC3339),
	}, nil
}

// DownloadAndInstallUpdate downloads the official Windows installer, verifies its SHA-256
// digest against SHA256SUMS.txt, launches it detached with cleanup flags, and quits TejonMap.
func (s *Service) DownloadAndInstallUpdate() (UpdateActionResult, error) {
	loc := s.currentLocale()
	ctx := s.baseContext()
	if s.currentPolicy().DisableUpdateChecks {
		s.recordPolicyBlockedAction(ctx, "DownloadAndInstallUpdate", "", "", "", "disable_update_checks", "enterprise policy disables update downloads", map[string]any{
			"operation": "DownloadAndInstallUpdate",
		})
		return UpdateActionResult{}, errors.New(msg(loc, "policy.updates_disabled"))
	}

	installMode := s.currentInstallMode()
	if installMode == updater.InstallModeUnsupported {
		return UpdateActionResult{}, errors.New(msg(loc, "update.unsupported_platform"))
	}
	if s.hasActiveUpdateBlockingWork() {
		return UpdateActionResult{}, errors.New(msg(loc, "update.busy_active_work"))
	}

	dlCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	if s.updateInFlight {
		s.mu.Unlock()
		cancel()
		return UpdateActionResult{}, errors.New(msg(loc, "update.already_downloading"))
	}
	s.updateInFlight = true
	s.updateCancel = cancel
	cachedRel := s.lastRelease
	launchFn := s.launchUpdateFn
	quitFn := s.quitAppFn
	s.mu.Unlock()

	defer func() {
		cancel()
		s.mu.Lock()
		s.updateInFlight = false
		s.updateCancel = nil
		s.mu.Unlock()
	}()

	bi := buildinfo.Current()
	client := s.getUpdaterClient()

	var rel updater.ReleaseInfo
	if cachedRel != nil && cachedRel.UpdateAvailable && cachedRel.InstallerURL != "" && cachedRel.ChecksumsURL != "" && cachedRel.ChecksumsSigURL != "" {
		rel = *cachedRel
	} else {
		fresh, err := client.CheckLatest(dlCtx, bi.Version, loc)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return UpdateActionResult{}, errors.New(msg(loc, "update.download_cancelled"))
			}
			return UpdateActionResult{}, errors.New(msg(loc, "update.check_failed", err))
		}
		rel = fresh
		relCopy := fresh
		s.mu.Lock()
		s.lastRelease = &relCopy
		s.mu.Unlock()
	}

	if !rel.UpdateAvailable {
		return UpdateActionResult{}, errors.New(msg(loc, "update.up_to_date"))
	}
	if rel.InstallerURL == "" || rel.ChecksumsURL == "" {
		return UpdateActionResult{}, errors.New(msg(loc, "update.missing_installer"))
	}
	if rel.ChecksumsSigURL == "" {
		return UpdateActionResult{}, errors.New(msg(loc, "update.signature_missing"))
	}

	downloaded, err := client.DownloadAndVerify(dlCtx, rel, func(p updater.DownloadProgress) {
		s.emitEvent("update:progress", UpdateProgressEvent{
			Phase:           p.Phase,
			Percent:         p.Percent,
			DownloadedBytes: p.DownloadedBytes,
			TotalBytes:      p.TotalBytes,
		})
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return UpdateActionResult{}, errors.New(msg(loc, "update.download_cancelled"))
		}
		if errors.Is(err, updater.ErrSignatureMissing) {
			return UpdateActionResult{}, errors.New(msg(loc, "update.signature_missing"))
		}
		if errors.Is(err, updater.ErrSignatureInvalid) {
			return UpdateActionResult{}, errors.New(msg(loc, "update.signature_failed"))
		}
		if errors.Is(err, updater.ErrChecksumMismatch) {
			return UpdateActionResult{}, errors.New(msg(loc, "update.checksum_failed"))
		}
		if errors.Is(err, updater.ErrInstallerMissing) || errors.Is(err, updater.ErrChecksumsMissing) {
			return UpdateActionResult{}, errors.New(msg(loc, "update.missing_installer"))
		}
		return UpdateActionResult{}, err
	}

	s.emitEvent("update:progress", UpdateProgressEvent{
		Phase:           "launching",
		Percent:         100,
		DownloadedBytes: downloaded.SizeBytes,
		TotalBytes:      downloaded.SizeBytes,
	})

	if launchFn == nil {
		launchFn = updater.LaunchInstaller
	}
	if err := launchFn(downloaded.InstallerPath, downloaded.TempDir, loc, os.Getpid(), installMode == updater.InstallModeInstalled); err != nil {
		_ = os.RemoveAll(downloaded.TempDir)
		return UpdateActionResult{}, err
	}

	if auditErr := s.recordAuditEvent(
		ctx,
		"update_started",
		"info",
		"",
		"",
		"",
		fmt.Sprintf("Launched verified installer %s (%s -> %s)", rel.InstallerName, buildinfo.FormatDisplay(bi), rel.LatestVersion),
		map[string]any{
			"current_version": buildinfo.FormatDisplay(bi),
			"target_version":  rel.LatestVersion,
			"installer_name":  rel.InstallerName,
			"sha256":          downloaded.SHA256,
			"install_mode":    installMode,
		},
	); auditErr != nil && !errors.Is(auditErr, secrets.ErrVaultLocked) {
		log.Printf("app: record update_started audit event failed: %s", scanner.SanitizeSecrets(auditErr.Error()))
	}

	go func() {
		time.Sleep(250 * time.Millisecond)
		if quitFn != nil {
			quitFn()
			return
		}
		s.mu.Lock()
		wailsCtx := s.ctx
		s.mu.Unlock()
		if wailsCtx != nil {
			runtime.Quit(wailsCtx)
		}
	}()

	return UpdateActionResult{
		Launched:      true,
		TargetVersion: rel.LatestVersion,
		InstallerName: rel.InstallerName,
		SHA256:        downloaded.SHA256,
		InstallMode:   installMode,
	}, nil
}

// CancelUpdateDownload cancels an in-flight update download if one is running.
func (s *Service) CancelUpdateDownload() error {
	s.mu.Lock()
	cancel := s.updateCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

// OpenReleasePage opens an official TejonMap GitHub Release URL in the user's browser.
func (s *Service) OpenReleasePage(rawURL string) error {
	loc := s.currentLocale()
	client := s.getUpdaterClient()
	target := strings.TrimSpace(rawURL)
	if target == "" {
		target = client.RepoReleasesURL()
	}
	if err := updater.ValidateReleasePageURL(target, updater.DefaultRepoOwner, updater.DefaultRepoName); err != nil {
		return errors.New(msg(loc, "update.invalid_url"))
	}
	s.mu.Lock()
	openFn := s.openBrowserFn
	wailsCtx := s.ctx
	s.mu.Unlock()
	if openFn != nil {
		openFn(target)
		return nil
	}
	if wailsCtx != nil {
		runtime.BrowserOpenURL(wailsCtx, target)
	}
	return nil
}
