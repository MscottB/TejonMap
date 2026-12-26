package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultRepoOwner        = "MscottB"
	DefaultRepoName         = "TejonMap"
	DefaultAPIBaseURL       = "https://api.github.com"
	DefaultWebBaseURL       = "https://github.com"
	MaxAPIResponseBytes     = 2 << 20   // 2 MiB
	MaxChecksumsBytes       = 1 << 20   // 1 MiB
	MaxInstallerBytes       = 150 << 20 // 150 MiB
	UpdateDirPrefix         = "TejonMap-update-"
	ExpectedInstallerSuffix = "-windows-amd64-setup.exe"
	ChecksumsAssetName      = "SHA256SUMS.txt"
	maxRedirects            = 5
	defaultCheckTimeout     = 15 * time.Second
	defaultDownloadTimeout  = 10 * time.Minute

	InstallModeInstalled   = "installed"
	InstallModePortable    = "portable"
	InstallModeUnsupported = "unsupported"
)

var (
	ErrUnsupportedPlatform = errors.New("in-app installer updates are only supported on Windows")
	ErrChecksumMismatch    = errors.New("installer SHA-256 verification failed")
	ErrChecksumsMissing    = errors.New("release does not provide SHA256SUMS.txt entry for installer")
	ErrInstallerMissing    = errors.New("release does not provide a Windows installer asset")
	ErrUntrustedURL        = errors.New("URL is not on an allowed GitHub HTTPS host")
	ErrDownloadTooLarge    = errors.New("downloaded file exceeds maximum allowed size")
)

var allowedDownloadHosts = map[string]bool{
	"api.github.com":                        true,
	"github.com":                            true,
	"objects.githubusercontent.com":         true,
	"release-assets.githubusercontent.com":  true,
	"github-releases.githubusercontent.com": true,
}

// ReleaseInfo summarizes the latest published GitHub Release relevant to TejonMap.
type ReleaseInfo struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseNotes    string `json:"release_notes"`
	ReleaseURL      string `json:"release_url"`
	PublishedAt     string `json:"published_at"`
	InstallerName   string `json:"installer_name"`
	InstallerURL    string `json:"installer_url"`
	InstallerSize   int64  `json:"installer_size"`
	ChecksumsURL    string `json:"checksums_url"`
	ChecksumsSigURL string `json:"checksums_sig_url"`
}

// DownloadProgress reports incremental progress during update download and verification.
type DownloadProgress struct {
	Phase           string `json:"phase"`
	Percent         int    `json:"percent"`
	DownloadedBytes int64  `json:"downloaded_bytes"`
	TotalBytes      int64  `json:"total_bytes"`
}

// DownloadedInstaller describes a SHA-256-verified installer staged in a temporary directory.
type DownloadedInstaller struct {
	InstallerPath string
	TempDir       string
	SHA256        string
	SizeBytes     int64
}

// Client queries GitHub Releases and downloads verified installers.
type Client struct {
	HTTPClient      *http.Client
	APIBaseURL      string
	WebBaseURL      string
	RepoOwner       string
	RepoName        string
	TempDir         string
	VerifyPublicKey ed25519.PublicKey
}

// NewClient constructs a Client targeting the official TejonMap GitHub repository.
func NewClient() *Client {
	return &Client{
		APIBaseURL: DefaultAPIBaseURL,
		WebBaseURL: DefaultWebBaseURL,
		RepoOwner:  DefaultRepoOwner,
		RepoName:   DefaultRepoName,
	}
}

func (c *Client) repoOwner() string {
	if c != nil && strings.TrimSpace(c.RepoOwner) != "" {
		return strings.TrimSpace(c.RepoOwner)
	}
	return DefaultRepoOwner
}

func (c *Client) repoName() string {
	if c != nil && strings.TrimSpace(c.RepoName) != "" {
		return strings.TrimSpace(c.RepoName)
	}
	return DefaultRepoName
}

func (c *Client) apiBaseURL() string {
	if c != nil && strings.TrimSpace(c.APIBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(c.APIBaseURL), "/")
	}
	return DefaultAPIBaseURL
}

func (c *Client) webBaseURL() string {
	if c != nil && strings.TrimSpace(c.WebBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(c.WebBaseURL), "/")
	}
	return DefaultWebBaseURL
}

func (c *Client) tempBaseDir() string {
	if c != nil && strings.TrimSpace(c.TempDir) != "" {
		return strings.TrimSpace(c.TempDir)
	}
	return os.TempDir()
}

func (c *Client) verifyPublicKey() (ed25519.PublicKey, error) {
	if c != nil && len(c.VerifyPublicKey) > 0 {
		if len(c.VerifyPublicKey) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("%w: configured public key length %d", ErrSignatureInvalid, len(c.VerifyPublicKey))
		}
		return c.VerifyPublicKey, nil
	}
	return EmbeddedReleasePublicKey()
}

// RepoReleasesURL returns the public GitHub Releases URL for the configured repository.
func (c *Client) RepoReleasesURL() string {
	return fmt.Sprintf("https://github.com/%s/%s/releases", c.repoOwner(), c.repoName())
}

// ExpectedInstallerName returns the canonical Windows NSIS installer filename
// bound to a normalized release version (e.g. "TejonMap-2.33.2-windows-amd64-setup.exe").
func ExpectedInstallerName(version string) string {
	norm := NormalizeVersion(version)
	if norm == "" {
		return ""
	}
	return fmt.Sprintf("TejonMap-%s%s", norm, ExpectedInstallerSuffix)
}

// ValidateAllowedURL enforces HTTPS and an allowlisted official GitHub host without userinfo.
func ValidateAllowedURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return fmt.Errorf("%w: empty URL", ErrUntrustedURL)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUntrustedURL, err)
	}
	if u.User != nil {
		return fmt.Errorf("%w: credentials in URL are forbidden", ErrUntrustedURL)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("%w: scheme %q is not https", ErrUntrustedURL, u.Scheme)
	}
	host := strings.ToLower(u.Hostname())
	if !allowedDownloadHosts[host] {
		return fmt.Errorf("%w: host %q is not allowlisted", ErrUntrustedURL, host)
	}
	return nil
}

// ValidateReleasePageURL ensures rawURL points strictly to an official TejonMap
// GitHub repository URL (https://github.com/<owner>/<repo>/...) or its GitHub Pages
// site (https://<owner>.github.io/<repo>/...).
func ValidateReleasePageURL(rawURL, owner, repo string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return fmt.Errorf("%w: empty URL", ErrUntrustedURL)
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.User != nil || !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("%w: invalid release URL", ErrUntrustedURL)
	}
	normOwner := strings.ToLower(strings.TrimSpace(owner))
	normRepo := strings.ToLower(strings.TrimSpace(repo))
	if normOwner == "" || normRepo == "" {
		return fmt.Errorf("%w: missing owner or repo", ErrUntrustedURL)
	}
	rawPathPart := trimmed
	if schemeIdx := strings.Index(rawPathPart, "://"); schemeIdx >= 0 {
		rawPathPart = rawPathPart[schemeIdx+3:]
		if slashIdx := strings.IndexByte(rawPathPart, '/'); slashIdx >= 0 {
			rawPathPart = rawPathPart[slashIdx:]
		} else {
			rawPathPart = ""
		}
	}
	if cut := strings.IndexAny(rawPathPart, "?#"); cut >= 0 {
		rawPathPart = rawPathPart[:cut]
	}
	for _, candidate := range []string{rawPathPart, u.RawPath, u.EscapedPath(), u.Path} {
		lower := strings.ToLower(candidate)
		if strings.Contains(lower, "%2e") || strings.Contains(lower, "%2f") || strings.Contains(lower, "%5c") || strings.Contains(candidate, `\`) {
			return fmt.Errorf("%w: encoded or backslash path traversal not allowed", ErrUntrustedURL)
		}
	}

	host := strings.ToLower(u.Hostname())
	cleanPath := strings.ToLower(path.Clean(u.Path))

	if host == "github.com" {
		expectedPrefix := "/" + normOwner + "/" + normRepo
		if cleanPath != expectedPrefix && !strings.HasPrefix(cleanPath, expectedPrefix+"/") {
			return fmt.Errorf("%w: path outside repository", ErrUntrustedURL)
		}
		return nil
	}

	if host == normOwner+".github.io" {
		expectedPrefix := "/" + normRepo
		if cleanPath != expectedPrefix && !strings.HasPrefix(cleanPath, expectedPrefix+"/") {
			return fmt.Errorf("%w: path outside official site", ErrUntrustedURL)
		}
		return nil
	}

	return fmt.Errorf("%w: host must be github.com or %s.github.io", ErrUntrustedURL, normOwner)
}

func (c *Client) httpClient(timeout time.Duration) *http.Client {
	base := c.HTTPClient
	var transport http.RoundTripper
	if base != nil {
		transport = base.Transport
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("%w: too many redirects", ErrUntrustedURL)
			}
			return ValidateAllowedURL(req.URL.String())
		},
	}
}

type githubReleaseDTO struct {
	TagName     string           `json:"tag_name"`
	Name        string           `json:"name"`
	Body        string           `json:"body"`
	HTMLURL     string           `json:"html_url"`
	Draft       bool             `json:"draft"`
	Prerelease  bool             `json:"prerelease"`
	PublishedAt string           `json:"published_at"`
	Assets      []githubAssetDTO `json:"assets"`
}

type githubAssetDTO struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// CheckLatest queries GitHub Releases for the latest stable release and compares it against currentVersion.
// When the unauthenticated GitHub REST API fails (for example HTTP 403/429 rate-limit behind a shared corporate VPN IP),
// it automatically falls back to the non-rate-limited official GitHub web redirect (github.com/<owner>/<repo>/releases/latest).
func (c *Client) CheckLatest(ctx context.Context, currentVersion, locale string) (ReleaseInfo, error) {
	info, apiErr := c.checkLatestViaAPI(ctx, currentVersion, locale)
	if apiErr == nil {
		return info, nil
	}
	if errors.Is(apiErr, context.Canceled) || errors.Is(apiErr, context.DeadlineExceeded) || errors.Is(apiErr, ErrUntrustedURL) {
		return ReleaseInfo{}, apiErr
	}

	fallbackInfo, webErr := c.checkLatestViaWebRedirect(ctx, currentVersion, locale)
	if webErr == nil {
		return fallbackInfo, nil
	}
	if errors.Is(webErr, ErrUntrustedURL) {
		return ReleaseInfo{}, webErr
	}
	return ReleaseInfo{}, fmt.Errorf("%w (fallback web check failed: %v)", apiErr, webErr)
}

func (c *Client) checkLatestViaAPI(ctx context.Context, currentVersion, locale string) (ReleaseInfo, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/releases/latest", c.apiBaseURL(), c.repoOwner(), c.repoName())
	if err := ValidateAllowedURL(endpoint); err != nil {
		return ReleaseInfo{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("build update check request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "TejonMap/"+NormalizeVersion(currentVersion))

	resp, err := c.httpClient(defaultCheckTimeout).Do(req)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("check latest release: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, fmt.Errorf("github releases API returned HTTP %d", resp.StatusCode)
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxAPIResponseBytes+1))
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("read release metadata: %w", err)
	}
	if int64(len(raw)) > MaxAPIResponseBytes {
		return ReleaseInfo{}, ErrDownloadTooLarge
	}

	var dto githubReleaseDTO
	if err := json.Unmarshal(raw, &dto); err != nil {
		return ReleaseInfo{}, fmt.Errorf("parse release metadata: %w", err)
	}

	info := ReleaseInfo{
		CurrentVersion: NormalizeVersion(currentVersion),
		LatestVersion:  NormalizeVersion(dto.TagName),
		ReleaseURL:     strings.TrimSpace(dto.HTMLURL),
		PublishedAt:    strings.TrimSpace(dto.PublishedAt),
	}
	if info.ReleaseURL == "" || ValidateReleasePageURL(info.ReleaseURL, c.repoOwner(), c.repoName()) != nil {
		info.ReleaseURL = c.RepoReleasesURL()
	}
	if dto.Draft || dto.Prerelease || info.LatestVersion == "" {
		info.UpdateAvailable = false
		return info, nil
	}

	info.ReleaseNotes = ExtractLocaleReleaseNotes(dto.Body, locale)
	info.UpdateAvailable = IsNewerVersion(currentVersion, dto.TagName)

	exactSetupName := ExpectedInstallerName(info.LatestVersion)
	for _, asset := range dto.Assets {
		name := strings.TrimSpace(asset.Name)
		dlURL := strings.TrimSpace(asset.BrowserDownloadURL)
		if name == ChecksumsAssetName && dlURL != "" {
			info.ChecksumsURL = dlURL
			continue
		}
		if name == ChecksumsSigAssetName && dlURL != "" {
			info.ChecksumsSigURL = dlURL
			continue
		}
		if exactSetupName != "" && strings.EqualFold(name, exactSetupName) && dlURL != "" {
			info.InstallerName = name
			info.InstallerURL = dlURL
			info.InstallerSize = asset.Size
		}
	}

	return info, nil
}

func (c *Client) checkLatestViaWebRedirect(ctx context.Context, currentVersion, locale string) (ReleaseInfo, error) {
	owner := c.repoOwner()
	repo := c.repoName()
	webBase := c.webBaseURL()
	endpoint := fmt.Sprintf("%s/%s/%s/releases/latest", webBase, owner, repo)
	if err := ValidateAllowedURL(endpoint); err != nil {
		return ReleaseInfo{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("build web release check request: %w", err)
	}
	req.Header.Set("User-Agent", "TejonMap/"+NormalizeVersion(currentVersion))

	noRedirectClient := c.httpClient(defaultCheckTimeout)
	noRedirectClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("check latest release via web redirect: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusMovedPermanently &&
		resp.StatusCode != http.StatusFound &&
		resp.StatusCode != http.StatusSeeOther &&
		resp.StatusCode != http.StatusTemporaryRedirect &&
		resp.StatusCode != http.StatusPermanentRedirect {
		return ReleaseInfo{}, fmt.Errorf("github releases web redirect returned HTTP %d", resp.StatusCode)
	}

	locRaw := strings.TrimSpace(resp.Header.Get("Location"))
	if locRaw == "" {
		return ReleaseInfo{}, errors.New("github releases web redirect missing Location header")
	}
	locParsed, err := req.URL.Parse(locRaw)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("parse web redirect Location: %w", err)
	}
	locURL := locParsed.String()
	if err := ValidateReleasePageURL(locURL, owner, repo); err != nil {
		return ReleaseInfo{}, err
	}

	const tagMarker = "/releases/tag/"
	idx := strings.Index(strings.ToLower(locParsed.Path), tagMarker)
	if idx < 0 {
		return ReleaseInfo{}, fmt.Errorf("unexpected release redirect path %q", locParsed.Path)
	}
	rawTag := strings.Trim(locParsed.Path[idx+len(tagMarker):], "/")
	if slash := strings.IndexByte(rawTag, '/'); slash >= 0 {
		rawTag = rawTag[:slash]
	}
	latestVer := NormalizeVersion(rawTag)
	if latestVer == "" {
		return ReleaseInfo{}, fmt.Errorf("could not parse version from release tag %q", rawTag)
	}

	installerName := fmt.Sprintf("TejonMap-%s%s", latestVer, ExpectedInstallerSuffix)
	encodedTag := url.PathEscape(rawTag)
	notes, publishedAt := c.fetchWebReleaseNotes(ctx, locURL, currentVersion, locale)
	return ReleaseInfo{
		CurrentVersion:  NormalizeVersion(currentVersion),
		LatestVersion:   latestVer,
		UpdateAvailable: IsNewerVersion(currentVersion, rawTag),
		ReleaseNotes:    notes,
		PublishedAt:     publishedAt,
		ReleaseURL:      locURL,
		InstallerName:   installerName,
		InstallerURL:    fmt.Sprintf("%s/%s/%s/releases/download/%s/%s", webBase, owner, repo, encodedTag, installerName),
		ChecksumsURL:    fmt.Sprintf("%s/%s/%s/releases/download/%s/%s", webBase, owner, repo, encodedTag, ChecksumsAssetName),
		ChecksumsSigURL: fmt.Sprintf("%s/%s/%s/releases/download/%s/%s", webBase, owner, repo, encodedTag, ChecksumsSigAssetName),
	}, nil
}

func (c *Client) fetchWebReleaseNotes(ctx context.Context, pageURL, currentVersion, locale string) (notes, publishedAt string) {
	if err := ValidateAllowedURL(pageURL); err != nil {
		return "", ""
	}
	if err := ValidateReleasePageURL(pageURL, c.repoOwner(), c.repoName()); err != nil {
		return "", ""
	}
	raw, status, err := c.fetchBoundedAsset(ctx, pageURL, "release page HTML", MaxAPIResponseBytes, currentVersion)
	if err != nil || status != http.StatusOK || len(raw) == 0 {
		return "", ""
	}
	htmlText := string(raw)
	return ExtractReleaseNotesFromHTML(htmlText, locale), ExtractPublishedAtFromHTML(htmlText)
}

// ParseSHA256Sum finds the expected lowercase 64-hex SHA-256 digest for targetFilename
// inside a standard SHA256SUMS.txt payload ("<hash>  <filename>" or "<hash> *<filename>").
func ParseSHA256Sum(content, targetFilename string) (string, error) {
	target := strings.TrimSpace(targetFilename)
	if target == "" {
		return "", ErrChecksumsMissing
	}
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}
		digest := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		if !strings.EqualFold(name, target) {
			continue
		}
		if len(digest) != 64 {
			return "", fmt.Errorf("%w: malformed sha256 length for %s", ErrChecksumsMissing, target)
		}
		if _, err := hex.DecodeString(digest); err != nil {
			return "", fmt.Errorf("%w: non-hex sha256 for %s", ErrChecksumsMissing, target)
		}
		return digest, nil
	}
	return "", fmt.Errorf("%w: %s", ErrChecksumsMissing, target)
}

// DownloadAndVerify downloads SHA256SUMS.txt and the Windows installer into a dedicated
// temporary directory, verifies the SHA-256 digest before returning, and deletes the
// temporary directory immediately on any error, cancellation, or checksum mismatch.
func (c *Client) DownloadAndVerify(
	ctx context.Context,
	rel ReleaseInfo,
	onProgress func(DownloadProgress),
) (DownloadedInstaller, error) {
	if strings.TrimSpace(rel.InstallerURL) == "" || strings.TrimSpace(rel.InstallerName) == "" {
		return DownloadedInstaller{}, ErrInstallerMissing
	}
	expectedName := ExpectedInstallerName(rel.LatestVersion)
	if expectedName == "" || !strings.EqualFold(strings.TrimSpace(rel.InstallerName), expectedName) {
		return DownloadedInstaller{}, fmt.Errorf("%w: installer %q does not match announced version %q", ErrInstallerMissing, rel.InstallerName, rel.LatestVersion)
	}
	if strings.TrimSpace(rel.ChecksumsURL) == "" {
		return DownloadedInstaller{}, ErrChecksumsMissing
	}
	if strings.TrimSpace(rel.ChecksumsSigURL) == "" {
		return DownloadedInstaller{}, ErrSignatureMissing
	}
	if err := ValidateAllowedURL(rel.ChecksumsURL); err != nil {
		return DownloadedInstaller{}, err
	}
	if err := ValidateAllowedURL(rel.ChecksumsSigURL); err != nil {
		return DownloadedInstaller{}, err
	}
	if err := ValidateAllowedURL(rel.InstallerURL); err != nil {
		return DownloadedInstaller{}, err
	}

	expectedSHA, err := c.fetchVerifiedExpectedSHA256(ctx, rel.ChecksumsURL, rel.ChecksumsSigURL, rel.InstallerName, rel.CurrentVersion)
	if err != nil {
		return DownloadedInstaller{}, err
	}

	safeVer := sanitizePathSegment(rel.LatestVersion)
	if safeVer == "" {
		safeVer = "latest"
	}
	tempDir, err := os.MkdirTemp(c.tempBaseDir(), UpdateDirPrefix+safeVer+"-")
	if err != nil {
		return DownloadedInstaller{}, fmt.Errorf("create update temp dir: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(tempDir)
		}
	}()

	safeName := filepath.Base(rel.InstallerName)
	if safeName == "." || safeName == ".." || safeName == "" || !strings.HasSuffix(strings.ToLower(safeName), ".exe") {
		return DownloadedInstaller{}, ErrInstallerMissing
	}
	destPath := filepath.Join(tempDir, safeName)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rel.InstallerURL, nil)
	if err != nil {
		return DownloadedInstaller{}, fmt.Errorf("build installer download request: %w", err)
	}
	req.Header.Set("User-Agent", "TejonMap/"+NormalizeVersion(rel.CurrentVersion))

	resp, err := c.httpClient(defaultDownloadTimeout).Do(req)
	if err != nil {
		return DownloadedInstaller{}, fmt.Errorf("download installer: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return DownloadedInstaller{}, fmt.Errorf("installer download returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > MaxInstallerBytes {
		return DownloadedInstaller{}, ErrDownloadTooLarge
	}

	totalBytes := resp.ContentLength
	if totalBytes <= 0 && rel.InstallerSize > 0 {
		totalBytes = rel.InstallerSize
	}

	outFile, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return DownloadedInstaller{}, fmt.Errorf("create temp installer file: %w", err)
	}

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, MaxInstallerBytes+1)
	buf := make([]byte, 32*1024)
	var written int64
	lastPct := -1

	emit := func(phase string, pct int, dl, total int64) {
		if onProgress != nil {
			onProgress(DownloadProgress{
				Phase:           phase,
				Percent:         pct,
				DownloadedBytes: dl,
				TotalBytes:      total,
			})
		}
	}
	emit("downloading", 0, 0, totalBytes)

	for {
		if err := ctx.Err(); err != nil {
			_ = outFile.Close()
			return DownloadedInstaller{}, err
		}
		n, readErr := limited.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > MaxInstallerBytes {
				_ = outFile.Close()
				return DownloadedInstaller{}, ErrDownloadTooLarge
			}
			if _, wErr := outFile.Write(buf[:n]); wErr != nil {
				_ = outFile.Close()
				return DownloadedInstaller{}, fmt.Errorf("write installer file: %w", wErr)
			}
			_, _ = hasher.Write(buf[:n])

			pct := 0
			if totalBytes > 0 {
				pct = int((written * 95) / totalBytes)
				if pct > 95 {
					pct = 95
				}
			}
			if pct != lastPct {
				lastPct = pct
				emit("downloading", pct, written, totalBytes)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = outFile.Close()
			return DownloadedInstaller{}, fmt.Errorf("read installer stream: %w", readErr)
		}
	}

	if err := outFile.Close(); err != nil {
		return DownloadedInstaller{}, fmt.Errorf("close installer file: %w", err)
	}

	emit("verifying", 98, written, totalBytes)
	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(actualSHA), []byte(expectedSHA)) != 1 {
		return DownloadedInstaller{}, fmt.Errorf("%w: expected %s, got %s", ErrChecksumMismatch, expectedSHA, actualSHA)
	}

	cleanup = false
	return DownloadedInstaller{
		InstallerPath: destPath,
		TempDir:       tempDir,
		SHA256:        actualSHA,
		SizeBytes:     written,
	}, nil
}

func (c *Client) fetchVerifiedExpectedSHA256(ctx context.Context, checksumsURL, checksumsSigURL, installerName, currentVersion string) (string, error) {
	pubKey, err := c.verifyPublicKey()
	if err != nil {
		return "", err
	}
	checksumsRaw, status, err := c.fetchBoundedAsset(ctx, checksumsURL, ChecksumsAssetName, MaxChecksumsBytes, currentVersion)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("%s download returned HTTP %d", ChecksumsAssetName, status)
	}

	sigRaw, sigStatus, err := c.fetchBoundedAsset(ctx, checksumsSigURL, ChecksumsSigAssetName, MaxChecksumsSigBytes, currentVersion)
	if err != nil {
		return "", err
	}
	if sigStatus == http.StatusNotFound {
		return "", fmt.Errorf("%w: HTTP 404", ErrSignatureMissing)
	}
	if sigStatus != http.StatusOK {
		return "", fmt.Errorf("%s download returned HTTP %d", ChecksumsSigAssetName, sigStatus)
	}

	if err := VerifyChecksumsSignature(checksumsRaw, sigRaw, pubKey); err != nil {
		return "", err
	}
	return ParseSHA256Sum(string(checksumsRaw), installerName)
}

func (c *Client) fetchBoundedAsset(ctx context.Context, assetURL, label string, maxBytes int64, currentVersion string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build %s request: %w", label, err)
	}
	req.Header.Set("User-Agent", "TejonMap/"+NormalizeVersion(currentVersion))

	resp, err := c.httpClient(defaultCheckTimeout).Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("download %s: %w", label, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read %s: %w", label, err)
	}
	if int64(len(raw)) > maxBytes {
		return nil, resp.StatusCode, ErrDownloadTooLarge
	}
	return raw, resp.StatusCode, nil
}

// CleanupStaleUpdateDirs removes leftover TejonMap-update-* directories inside baseTempDir.
// It ignores locked files and never follows symlinks.
func CleanupStaleUpdateDirs(baseTempDir string) int {
	base := strings.TrimSpace(baseTempDir)
	if base == "" {
		return 0
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return 0
	}
	removed := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, UpdateDirPrefix) {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		fullPath := filepath.Join(base, name)
		if err := os.RemoveAll(fullPath); err == nil {
			removed++
		}
	}
	return removed
}

func sanitizePathSegment(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), ".-_")
}
