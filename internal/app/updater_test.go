package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tejonmap/internal/policy"
	"tejonmap/internal/scanner"
	"tejonmap/internal/secrets"
	"tejonmap/internal/storage"
	"tejonmap/internal/updater"
)

func newUpdaterTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	vault, err := secrets.NewVault(dir, newMemKeyring(), xorProtector{mask: 0x5A})
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	store, err := storage.Open(filepath.Join(dir, "tejonmap.db"), vault)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	svc := NewService(store, vault, scanner.NewRegistry())
	svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{Source: policy.SourceNone}))
	return svc
}

type mockUpdateTransport func(req *http.Request) (*http.Response, error)

func (f mockUpdateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func makeUpdaterHTTPResp(status int, body []byte) *http.Response {
	return &http.Response{
		StatusCode:    status,
		Header:        make(http.Header),
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

func TestUpdaterSettingsAndPolicyBlocking(t *testing.T) {
	svc := newUpdaterTestService(t)
	svc.detectInstallModeFn = func() string { return updater.InstallModeInstalled }

	settings, err := svc.GetUpdateSettings()
	if err != nil {
		t.Fatalf("GetUpdateSettings: %v", err)
	}
	if !settings.AutoCheckUpdates {
		t.Fatalf("expected AutoCheckUpdates default true")
	}
	if settings.BlockedByPolicy {
		t.Fatalf("expected BlockedByPolicy false")
	}
	if strings.TrimSpace(settings.CurrentVersion) == "" {
		t.Fatalf("expected non-empty CurrentVersion")
	}

	updated, err := svc.SetAutoCheckUpdates(false)
	if err != nil {
		t.Fatalf("SetAutoCheckUpdates(false): %v", err)
	}
	if updated.AutoCheckUpdates {
		t.Fatalf("expected AutoCheckUpdates false after persisting")
	}

	svc.setPolicyProvider(policy.NewStaticProvider(policy.EnterprisePolicy{
		Active:              true,
		Source:              policy.SourceFile,
		DisableUpdateChecks: true,
	}))

	blockedSettings, err := svc.GetUpdateSettings()
	if err != nil {
		t.Fatalf("GetUpdateSettings under policy: %v", err)
	}
	if !blockedSettings.BlockedByPolicy {
		t.Fatalf("expected BlockedByPolicy true")
	}

	if _, err := svc.CheckForUpdates(); err == nil || !strings.Contains(err.Error(), "política TI") {
		t.Fatalf("expected policy block error on CheckForUpdates, got %v", err)
	}
	if _, err := svc.DownloadAndInstallUpdate(); err == nil || !strings.Contains(err.Error(), "política TI") {
		t.Fatalf("expected policy block error on DownloadAndInstallUpdate, got %v", err)
	}
}

func TestUpdaterDownloadVerifyLaunchAuditAndQuit(t *testing.T) {
	svc := newUpdaterTestService(t)
	svc.detectInstallModeFn = func() string { return updater.InstallModeInstalled }

	installerData := []byte("fake-verified-tejonmap-9.9.9-setup")
	sum := sha256.Sum256(installerData)
	sumHex := hex.EncodeToString(sum[:])

	releaseJSON := []byte(`{
		"tag_name": "v9.9.9",
		"body": "### Español\n- Nueva función.\n\n### English\n- New feature.",
		"html_url": "https://github.com/MscottB/TejonMap/releases/tag/v9.9.9",
		"draft": false,
		"prerelease": false,
		"published_at": "2026-12-07T12:00:00Z",
		"assets": [
			{
				"name": "TejonMap-9.9.9-windows-amd64-setup.exe",
				"size": 34,
				"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v9.9.9/TejonMap-9.9.9-windows-amd64-setup.exe"
			},
			{
				"name": "SHA256SUMS.txt",
				"size": 100,
				"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v9.9.9/SHA256SUMS.txt"
			},
			{
				"name": "SHA256SUMS.txt.sig",
				"size": 89,
				"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v9.9.9/SHA256SUMS.txt.sig"
			}
		]
	}`)
	checksumsData := []byte(sumHex + "  TejonMap-9.9.9-windows-amd64-setup.exe\n")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate test ed25519 key: %v", err)
	}
	sigData := []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, checksumsData)) + "\n")

	uClient := updater.NewClient()
	uClient.TempDir = t.TempDir()
	uClient.VerifyPublicKey = pub
	uClient.HTTPClient = &http.Client{
		Transport: mockUpdateTransport(func(req *http.Request) (*http.Response, error) {
			switch {
			case strings.HasSuffix(req.URL.Path, "/releases/latest"):
				return makeUpdaterHTTPResp(http.StatusOK, releaseJSON), nil
			case strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt"):
				return makeUpdaterHTTPResp(http.StatusOK, checksumsData), nil
			case strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt.sig"):
				return makeUpdaterHTTPResp(http.StatusOK, sigData), nil
			default:
				return makeUpdaterHTTPResp(http.StatusOK, installerData), nil
			}
		}),
	}
	svc.updaterClient = uClient

	var (
		launchedPath  string
		launchedTemp  string
		launchedIsUpd bool
		quitCh        = make(chan struct{}, 1)
		mu            sync.Mutex
		events        []UpdateProgressEvent
	)
	svc.setEventEmitter(func(_ context.Context, name string, data ...any) {
		if name == "update:progress" && len(data) > 0 {
			if ev, ok := data[0].(UpdateProgressEvent); ok {
				mu.Lock()
				events = append(events, ev)
				mu.Unlock()
			}
		}
	})
	svc.launchUpdateFn = func(installerPath, tempDir, locale string, pid int, isInstalled bool) error {
		launchedPath = installerPath
		launchedTemp = tempDir
		launchedIsUpd = isInstalled
		return nil
	}
	svc.quitAppFn = func() {
		quitCh <- struct{}{}
	}

	checkRes, err := svc.CheckForUpdates()
	if err != nil {
		t.Fatalf("CheckForUpdates: %v", err)
	}
	if !checkRes.UpdateAvailable || checkRes.LatestVersion != "9.9.9" {
		t.Fatalf("unexpected check result: %+v", checkRes)
	}
	if !strings.Contains(checkRes.ReleaseNotes, "Nueva función") {
		t.Fatalf("expected Spanish notes, got %q", checkRes.ReleaseNotes)
	}

	// Block while a scan is active
	svc.mu.Lock()
	svc.activeScans["srv-busy"] = &activeScan{}
	svc.mu.Unlock()
	if _, err := svc.DownloadAndInstallUpdate(); err == nil || !strings.Contains(err.Error(), "escaneos") {
		t.Fatalf("expected busy error while scan active, got %v", err)
	}
	svc.mu.Lock()
	delete(svc.activeScans, "srv-busy")
	svc.mu.Unlock()

	actionRes, err := svc.DownloadAndInstallUpdate()
	if err != nil {
		t.Fatalf("DownloadAndInstallUpdate: %v", err)
	}
	if !actionRes.Launched || actionRes.SHA256 != sumHex || !launchedIsUpd {
		t.Fatalf("unexpected launch result: %+v isUpd=%v", actionRes, launchedIsUpd)
	}
	if _, statErr := os.Stat(launchedPath); statErr != nil {
		t.Fatalf("expected staged installer at %s: %v", launchedPath, statErr)
	}
	_ = os.RemoveAll(launchedTemp)

	select {
	case <-quitCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected quitAppFn to be triggered after launch")
	}

	page, err := svc.ListSecurityAuditLog(storage.SecurityAuditFilter{EventType: "update_started", Limit: 10})
	if err != nil {
		t.Fatalf("ListSecurityAuditLog: %v", err)
	}
	if len(page.Entries) == 0 {
		t.Fatalf("expected update_started audit log entry")
	}
	mu.Lock()
	evCount := len(events)
	mu.Unlock()
	if evCount == 0 {
		t.Fatalf("expected update:progress events to be emitted")
	}
}

func TestOpenReleasePageValidation(t *testing.T) {
	svc := newUpdaterTestService(t)
	opened := ""
	svc.openBrowserFn = func(url string) { opened = url }

	if err := svc.OpenReleasePage("https://github.com/MscottB/TejonMap/releases/tag/v2.4.0"); err != nil {
		t.Fatalf("expected valid release URL allowed, got %v", err)
	}
	if opened != "https://github.com/MscottB/TejonMap/releases/tag/v2.4.0" {
		t.Fatalf("unexpected opened URL %q", opened)
	}

	if err := svc.OpenReleasePage("https://mscottb.github.io/TejonMap/"); err != nil {
		t.Fatalf("expected official site URL allowed, got %v", err)
	}
	if opened != "https://mscottb.github.io/TejonMap/" {
		t.Fatalf("unexpected opened site URL %q", opened)
	}

	if err := svc.OpenReleasePage("https://evil.example.com/phish"); err == nil {
		t.Fatalf("expected untrusted URL rejected")
	}
}

func TestUpdaterBlocksMissingOrInvalidEd25519Signature(t *testing.T) {
	svc := newUpdaterTestService(t)
	svc.detectInstallModeFn = func() string { return updater.InstallModeInstalled }

	launched := false
	svc.launchUpdateFn = func(string, string, string, int, bool) error {
		launched = true
		return nil
	}

	t.Run("missing_sig_asset", func(t *testing.T) {
		releaseJSON := []byte(`{
			"tag_name": "v9.9.9",
			"html_url": "https://github.com/MscottB/TejonMap/releases/tag/v9.9.9",
			"assets": [
				{"name": "TejonMap-9.9.9-windows-amd64-setup.exe", "size": 10, "browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v9.9.9/TejonMap-9.9.9-windows-amd64-setup.exe"},
				{"name": "SHA256SUMS.txt", "size": 80, "browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v9.9.9/SHA256SUMS.txt"}
			]
		}`)
		uClient := updater.NewClient()
		uClient.TempDir = t.TempDir()
		uClient.HTTPClient = &http.Client{
			Transport: mockUpdateTransport(func(req *http.Request) (*http.Response, error) {
				return makeUpdaterHTTPResp(http.StatusOK, releaseJSON), nil
			}),
		}
		svc.updaterClient = uClient
		svc.lastRelease = nil

		_, err := svc.DownloadAndInstallUpdate()
		if err == nil || !strings.Contains(err.Error(), "SHA256SUMS.txt.sig") {
			t.Fatalf("expected localized missing signature error, got %v", err)
		}
		if launched {
			t.Fatalf("installer must not launch when signature is missing")
		}
	})

	t.Run("invalid_sig_blocked", func(t *testing.T) {
		pub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("generate pub: %v", err)
		}
		releaseJSON := []byte(`{
			"tag_name": "v9.9.9",
			"html_url": "https://github.com/MscottB/TejonMap/releases/tag/v9.9.9",
			"assets": [
				{"name": "TejonMap-9.9.9-windows-amd64-setup.exe", "size": 10, "browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v9.9.9/TejonMap-9.9.9-windows-amd64-setup.exe"},
				{"name": "SHA256SUMS.txt", "size": 80, "browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v9.9.9/SHA256SUMS.txt"},
				{"name": "SHA256SUMS.txt.sig", "size": 89, "browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v9.9.9/SHA256SUMS.txt.sig"}
			]
		}`)
		uClient := updater.NewClient()
		uClient.TempDir = t.TempDir()
		uClient.VerifyPublicKey = pub
		uClient.HTTPClient = &http.Client{
			Transport: mockUpdateTransport(func(req *http.Request) (*http.Response, error) {
				switch {
				case strings.HasSuffix(req.URL.Path, "/releases/latest"):
					return makeUpdaterHTTPResp(http.StatusOK, releaseJSON), nil
				case strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt"):
					return makeUpdaterHTTPResp(http.StatusOK, []byte(strings.Repeat("a", 64)+"  TejonMap-9.9.9-windows-amd64-setup.exe\n")), nil
				default:
					return makeUpdaterHTTPResp(http.StatusOK, []byte(base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))+"\n")), nil
				}
			}),
		}
		svc.updaterClient = uClient
		svc.lastRelease = nil

		_, err = svc.DownloadAndInstallUpdate()
		if err == nil || !strings.Contains(err.Error(), "Ed25519") {
			t.Fatalf("expected localized invalid Ed25519 signature error, got %v", err)
		}
		if launched {
			t.Fatalf("installer must not launch when signature is invalid")
		}
	})
}
