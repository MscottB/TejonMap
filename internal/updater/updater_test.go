package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newSignedTestClient(t *testing.T) (*Client, func(string) string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate test ed25519 key: %v", err)
	}
	client := NewClient()
	client.TempDir = t.TempDir()
	client.VerifyPublicKey = pub
	sign := func(body string) string {
		return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(body))) + "\n"
	}
	return client, sign
}

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func makeResponse(status int, body string, headers map[string]string) *http.Response {
	h := make(http.Header)
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode:    status,
		Header:        h,
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
	}
}

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		current string
		latest  string
		want    bool
	}{
		{"2.3.2", "2.4.0", true},
		{"v2.3.2", "v2.4.0", true},
		{"2.3.2-dev", "2.4.0", true},
		{"2.3.2-e69219d", "2.3.2", false},
		{"2.3.2-e69219d-dirty", "2.3.2", false},
		{"2.4.0", "2.4.0", false},
		{"2.4.0", "2.3.9", false},
		{"3.0.0", "2.9.9", false},
		{"2.3.2", "2.3.3", true},
		{"invalid", "2.4.0", false},
		{"2.3.2", "invalid", false},
	}
	for _, tc := range cases {
		if got := IsNewerVersion(tc.current, tc.latest); got != tc.want {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestExtractLocaleReleaseNotes(t *testing.T) {
	body := `### Español
- Instalador oficial para Windows.
- Actualizador integrado con verificación SHA-256.

### English
- Official Windows installer.
- Built-in updater with SHA-256 verification.`

	es := ExtractLocaleReleaseNotes(body, "es")
	if !strings.Contains(es, "Instalador oficial") || strings.Contains(es, "Official Windows") {
		t.Fatalf("unexpected es notes: %q", es)
	}

	en := ExtractLocaleReleaseNotes(body, "en-US")
	if !strings.Contains(en, "Official Windows") || strings.Contains(en, "Instalador oficial") {
		t.Fatalf("unexpected en notes: %q", en)
	}

	plain := "- Simple single-language note."
	if got := ExtractLocaleReleaseNotes(plain, "en"); got != plain {
		t.Fatalf("expected fallback to plain body, got %q", got)
	}
}

func TestValidateAllowedURLAndReleasePageURL(t *testing.T) {
	valid := []string{
		"https://api.github.com/repos/MscottB/TejonMap/releases/latest",
		"https://github.com/MscottB/TejonMap/releases/download/v2.4.0/TejonMap-2.4.0-windows-amd64-setup.exe",
		"https://objects.githubusercontent.com/github-production-release-asset-2e65be/abc",
		"https://release-assets.githubusercontent.com/asset/123",
	}
	for _, u := range valid {
		if err := ValidateAllowedURL(u); err != nil {
			t.Errorf("ValidateAllowedURL(%q) unexpected error: %v", u, err)
		}
	}

	invalid := []string{
		"",
		"http://github.com/MscottB/TejonMap/releases/latest",
		"https://evil.example.com/setup.exe",
		"https://user:pass@github.com/MscottB/TejonMap/releases",
		"file:///C:/temp/setup.exe",
	}
	for _, u := range invalid {
		if err := ValidateAllowedURL(u); err == nil {
			t.Errorf("ValidateAllowedURL(%q) expected error, got nil", u)
		}
	}

	if err := ValidateReleasePageURL("https://github.com/MscottB/TejonMap/releases/tag/v2.4.0", "MscottB", "TejonMap"); err != nil {
		t.Fatalf("expected valid release page URL, got %v", err)
	}
	if err := ValidateReleasePageURL("https://github.com/MscottB/TejonMap", "MscottB", "TejonMap"); err != nil {
		t.Fatalf("expected valid repo root URL, got %v", err)
	}
	if err := ValidateReleasePageURL("https://mscottb.github.io/TejonMap/", "MscottB", "TejonMap"); err != nil {
		t.Fatalf("expected valid GitHub Pages URL, got %v", err)
	}
	if err := ValidateReleasePageURL("https://mscottb.github.io/TejonMap/ayuda.html", "MscottB", "TejonMap"); err != nil {
		t.Fatalf("expected valid GitHub Pages help URL, got %v", err)
	}
	for _, bad := range []string{
		"https://github.com/OtherUser/OtherRepo/releases",
		"https://mscottb.github.io/OtherRepo/",
		"https://otheruser.github.io/TejonMap/",
		"http://mscottb.github.io/TejonMap/",
	} {
		if err := ValidateReleasePageURL(bad, "MscottB", "TejonMap"); err == nil {
			t.Fatalf("expected error for untrusted URL %q", bad)
		}
	}
}

func TestValidateReleasePageURLRejectsTraversalD30(t *testing.T) {
	badURLs := []string{
		"https://github.com/MscottB/TejonMap/../OtherRepo/releases",
		"https://github.com/MscottB/TejonMap/releases/../../other/repo",
		"https://github.com/MscottB/TejonMap/%2e%2e/OtherRepo",
		"https://github.com/MscottB/TejonMap/%2E%2E/OtherRepo",
		"https://github.com/MscottB/TejonMap/releases%2f..%2f..%2fother",
		"https://github.com/MscottB/TejonMap/releases%5c..%5cother",
		`https://github.com/MscottB/TejonMap/releases\..\other`,
		"https://mscottb.github.io/TejonMap/../other/",
		"https://mscottb.github.io/TejonMap/%2e%2e/other/",
	}
	for _, u := range badURLs {
		if err := ValidateReleasePageURL(u, "MscottB", "TejonMap"); err == nil {
			t.Errorf("D30: ValidateReleasePageURL(%q) accepted traversal/encoded path, want error", u)
		}
	}

	goodURLs := []string{
		"https://github.com/MscottB/TejonMap",
		"https://github.com/MscottB/TejonMap/",
		"https://github.com/MscottB/TejonMap/releases/tag/v2.26.3",
		"https://mscottb.github.io/TejonMap/",
		"https://mscottb.github.io/TejonMap/ayuda.html",
	}
	for _, u := range goodURLs {
		if err := ValidateReleasePageURL(u, "MscottB", "TejonMap"); err != nil {
			t.Errorf("D30: ValidateReleasePageURL(%q) rejected valid URL: %v", u, err)
		}
	}
}

func TestCheckLatestAndDownloadAndVerifySuccess(t *testing.T) {
	installerBytes := []byte("MZ-fake-tejonmap-nsis-setup-binary-payload-for-test")
	sum := sha256.Sum256(installerBytes)
	expectedHex := hex.EncodeToString(sum[:])

	const releaseJSON = `{
		"tag_name": "v2.5.0",
		"body": "### Español\n- Mejora de pruebas.\n\n### English\n- Test improvement.",
		"html_url": "https://github.com/MscottB/TejonMap/releases/tag/v2.5.0",
		"draft": false,
		"prerelease": false,
		"published_at": "2026-12-07T10:00:00Z",
		"assets": [
			{
				"name": "TejonMap-2.5.0-windows-amd64.exe",
				"size": 1000,
				"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/TejonMap-2.5.0-windows-amd64.exe"
			},
			{
				"name": "TejonMap-2.5.0-windows-amd64-setup.exe",
				"size": 51,
				"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/TejonMap-2.5.0-windows-amd64-setup.exe"
			},
			{
				"name": "SHA256SUMS.txt",
				"size": 120,
				"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt"
			},
			{
				"name": "SHA256SUMS.txt.sig",
				"size": 89,
				"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt.sig"
			}
		]
	}`

	checksumsBody := expectedHex + "  TejonMap-2.5.0-windows-amd64-setup.exe\n"

	client, sign := newSignedTestClient(t)
	checksumsSig := sign(checksumsBody)
	client.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://api.github.com/repos/MscottB/TejonMap/releases/latest":
				return makeResponse(http.StatusOK, releaseJSON, nil), nil
			case "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt":
				return makeResponse(http.StatusOK, checksumsBody, nil), nil
			case "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt.sig":
				return makeResponse(http.StatusOK, checksumsSig, nil), nil
			case "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/TejonMap-2.5.0-windows-amd64-setup.exe":
				// Simulate GitHub's 302 redirect to official objects.githubusercontent.com
				return makeResponse(http.StatusFound, "", map[string]string{
					"Location": "https://objects.githubusercontent.com/release-assets/tejonmap-2.5.0-setup.exe",
				}), nil
			case "https://objects.githubusercontent.com/release-assets/tejonmap-2.5.0-setup.exe":
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        make(http.Header),
					Body:          io.NopCloser(bytes.NewReader(installerBytes)),
					ContentLength: int64(len(installerBytes)),
				}, nil
			default:
				return makeResponse(http.StatusNotFound, "not found", nil), nil
			}
		}),
	}

	rel, err := client.CheckLatest(context.Background(), "2.4.0", "es")
	if err != nil {
		t.Fatalf("CheckLatest failed: %v", err)
	}
	if !rel.UpdateAvailable || rel.LatestVersion != "2.5.0" {
		t.Fatalf("expected UpdateAvailable=true LatestVersion=2.5.0, got %+v", rel)
	}
	if !strings.Contains(rel.ReleaseNotes, "Mejora de pruebas") {
		t.Fatalf("expected localized es notes, got %q", rel.ReleaseNotes)
	}

	var phases []string
	dl, err := client.DownloadAndVerify(context.Background(), rel, func(p DownloadProgress) {
		phases = append(phases, p.Phase)
	})
	if err != nil {
		t.Fatalf("DownloadAndVerify failed: %v", err)
	}
	if dl.SHA256 != expectedHex {
		t.Fatalf("got sha256=%q, want %q", dl.SHA256, expectedHex)
	}
	if _, statErr := os.Stat(dl.InstallerPath); statErr != nil {
		t.Fatalf("expected downloaded installer at %s: %v", dl.InstallerPath, statErr)
	}
	if len(phases) < 2 || phases[len(phases)-1] != "verifying" {
		t.Fatalf("expected downloading + verifying progress events, got %v", phases)
	}
}

func TestDownloadAndVerifyRejectsUntrustedRedirectAndChecksumMismatchAndCleansTemp(t *testing.T) {
	t.Run("untrusted_redirect_blocked", func(t *testing.T) {
		client, sign := newSignedTestClient(t)
		tempBase := client.TempDir
		sums := strings.Repeat("a", 64) + "  TejonMap-2.5.0-windows-amd64-setup.exe\n"
		sig := sign(sums)
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt") {
					return makeResponse(http.StatusOK, sums, nil), nil
				}
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt.sig") {
					return makeResponse(http.StatusOK, sig, nil), nil
				}
				return makeResponse(http.StatusFound, "", map[string]string{
					"Location": "https://evil.example.com/malware.exe",
				}), nil
			}),
		}

		_, err := client.DownloadAndVerify(context.Background(), ReleaseInfo{
			CurrentVersion:  "2.4.0",
			LatestVersion:   "2.5.0",
			InstallerName:   "TejonMap-2.5.0-windows-amd64-setup.exe",
			InstallerURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/TejonMap-2.5.0-windows-amd64-setup.exe",
			ChecksumsURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt",
			ChecksumsSigURL: "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt.sig",
		}, nil)
		if err == nil || !errors.Is(err, ErrUntrustedURL) {
			t.Fatalf("expected ErrUntrustedURL, got %v", err)
		}
		entries, _ := os.ReadDir(tempBase)
		if len(entries) != 0 {
			t.Fatalf("expected temp dir cleaned up on redirect error, found %d entries", len(entries))
		}
	})

	t.Run("checksum_mismatch_deletes_temp_dir", func(t *testing.T) {
		client, sign := newSignedTestClient(t)
		tempBase := client.TempDir
		sums := strings.Repeat("0", 64) + "  TejonMap-2.5.0-windows-amd64-setup.exe\n"
		sig := sign(sums)
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt") {
					return makeResponse(http.StatusOK, sums, nil), nil
				}
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt.sig") {
					return makeResponse(http.StatusOK, sig, nil), nil
				}
				return makeResponse(http.StatusOK, "tampered-installer-content", nil), nil
			}),
		}

		_, err := client.DownloadAndVerify(context.Background(), ReleaseInfo{
			CurrentVersion:  "2.4.0",
			LatestVersion:   "2.5.0",
			InstallerName:   "TejonMap-2.5.0-windows-amd64-setup.exe",
			InstallerURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/TejonMap-2.5.0-windows-amd64-setup.exe",
			ChecksumsURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt",
			ChecksumsSigURL: "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt.sig",
		}, nil)
		if err == nil || !errors.Is(err, ErrChecksumMismatch) {
			t.Fatalf("expected ErrChecksumMismatch, got %v", err)
		}
		entries, _ := os.ReadDir(tempBase)
		if len(entries) != 0 {
			t.Fatalf("expected temp dir cleaned up on checksum mismatch, found %d entries", len(entries))
		}
	})

	t.Run("missing_checksums_fails_closed", func(t *testing.T) {
		client := NewClient()
		_, err := client.DownloadAndVerify(context.Background(), ReleaseInfo{
			CurrentVersion:  "2.4.0",
			LatestVersion:   "2.5.0",
			InstallerName:   "TejonMap-2.5.0-windows-amd64-setup.exe",
			InstallerURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/TejonMap-2.5.0-windows-amd64-setup.exe",
			ChecksumsURL:    "",
			ChecksumsSigURL: "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt.sig",
		}, nil)
		if !errors.Is(err, ErrChecksumsMissing) {
			t.Fatalf("expected ErrChecksumsMissing, got %v", err)
		}
	})

	t.Run("cancelled_context_cleans_temp_dir", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		client, sign := newSignedTestClient(t)
		tempBase := client.TempDir
		sums := strings.Repeat("a", 64) + "  TejonMap-2.5.0-windows-amd64-setup.exe\n"
		sig := sign(sums)
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt") {
					return makeResponse(http.StatusOK, sums, nil), nil
				}
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt.sig") {
					return makeResponse(http.StatusOK, sig, nil), nil
				}
				cancel()
				return makeResponse(http.StatusOK, "partial-data", nil), nil
			}),
		}

		_, err := client.DownloadAndVerify(ctx, ReleaseInfo{
			CurrentVersion:  "2.4.0",
			LatestVersion:   "2.5.0",
			InstallerName:   "TejonMap-2.5.0-windows-amd64-setup.exe",
			InstallerURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/TejonMap-2.5.0-windows-amd64-setup.exe",
			ChecksumsURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt",
			ChecksumsSigURL: "https://github.com/MscottB/TejonMap/releases/download/v2.5.0/SHA256SUMS.txt.sig",
		}, nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
		entries, _ := os.ReadDir(tempBase)
		if len(entries) != 0 {
			t.Fatalf("expected temp dir cleaned up on cancel, found %d entries", len(entries))
		}
	})
}

func TestCleanupStaleUpdateDirs(t *testing.T) {
	base := t.TempDir()
	stale1 := filepath.Join(base, UpdateDirPrefix+"2.4.0-111")
	stale2 := filepath.Join(base, UpdateDirPrefix+"2.5.0-222")
	unrelatedDir := filepath.Join(base, "other-app-temp")
	unrelatedFile := filepath.Join(base, UpdateDirPrefix+"not-a-dir.tmp")

	for _, d := range []string{stale1, stale2, unrelatedDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	if err := os.WriteFile(filepath.Join(stale1, "setup.exe"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write stale file: %v", err)
	}
	if err := os.WriteFile(unrelatedFile, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write unrelated file: %v", err)
	}

	removed := CleanupStaleUpdateDirs(base)
	if removed != 2 {
		t.Fatalf("CleanupStaleUpdateDirs removed %d dirs, want 2", removed)
	}
	if _, err := os.Stat(stale1); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %s removed", stale1)
	}
	if _, err := os.Stat(unrelatedDir); err != nil {
		t.Fatalf("expected unrelatedDir preserved: %v", err)
	}
	if _, err := os.Stat(unrelatedFile); err != nil {
		t.Fatalf("expected non-dir file preserved: %v", err)
	}
}

func TestInstallerScriptAndBrandedBMPAssets(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	nsiPath := filepath.Join(repoRoot, "build", "windows", "installer", "tejonmap.nsi")
	rawNSI, err := os.ReadFile(nsiPath)
	if err != nil {
		t.Fatalf("read tejonmap.nsi: %v", err)
	}
	nsi := string(rawNSI)

	requiredDirectives := []string{
		"Unicode True",
		"RequestExecutionLevel user",
		`${AtLeastWin10}`,
		`${RunningX64}`,
		"SetRegView 32",
		"SetRegView 64",
		`${VersionCompare}`,
		"MUI_WELCOMEFINISHPAGE_BITMAP",
		"MUI_HEADERIMAGE_BITMAP",
		`!insertmacro MUI_LANGUAGE "Spanish"`,
		`!insertmacro MUI_LANGUAGE "English"`,
		"Instalar TejonMap",
		"Actualizar TejonMap",
		"Reinstalar TejonMap",
		"ValidateCleanupDir",
		"Function .onGUIEnd",
	}
	for _, needle := range requiredDirectives {
		if !strings.Contains(nsi, needle) {
			t.Errorf("tejonmap.nsi missing required directive/copy: %q", needle)
		}
	}

	// Verify balanced Function/FunctionEnd, Section/SectionEnd, and ${If}/${EndIf}
	var fnCount, fnEndCount, secCount, secEndCount, ifCount, endIfCount int
	for _, line := range strings.Split(strings.ReplaceAll(nsi, "\r\n", "\n"), "\n") {
		tr := strings.TrimSpace(line)
		if strings.HasPrefix(tr, ";") {
			continue
		}
		if strings.HasPrefix(tr, "Function ") {
			fnCount++
		} else if tr == "FunctionEnd" {
			fnEndCount++
		}
		if strings.HasPrefix(tr, "Section ") {
			secCount++
		} else if tr == "SectionEnd" {
			secEndCount++
		}
		if strings.HasPrefix(tr, "${If}") || strings.HasPrefix(tr, "${IfNot}") {
			ifCount++
		} else if tr == "${EndIf}" {
			endIfCount++
		}
	}
	if fnCount != fnEndCount || fnCount == 0 {
		t.Errorf("unbalanced Function (%d) vs FunctionEnd (%d)", fnCount, fnEndCount)
	}
	if secCount != secEndCount || secCount == 0 {
		t.Errorf("unbalanced Section (%d) vs SectionEnd (%d)", secCount, secEndCount)
	}
	if ifCount != endIfCount || ifCount == 0 {
		t.Errorf("unbalanced ${If}/${IfNot} (%d) vs ${EndIf} (%d)", ifCount, endIfCount)
	}

	// Verify branded BMP assets are valid uncompressed 24-bit BI_RGB BMPs with exact MUI2 dimensions
	assertBMP24(t, filepath.Join(repoRoot, "build", "windows", "installer", "assets", "welcome.bmp"), 164, 314)
	assertBMP24(t, filepath.Join(repoRoot, "build", "windows", "installer", "assets", "header.bmp"), 150, 57)
}

func assertBMP24(t *testing.T, path string, wantW, wantH int) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if len(raw) < 54 || raw[0] != 'B' || raw[1] != 'M' {
		t.Fatalf("%s is not a valid BMP file", path)
	}
	w := int(int32(binary.LittleEndian.Uint32(raw[18:22])))
	h := int(int32(binary.LittleEndian.Uint32(raw[22:26])))
	bpp := int(binary.LittleEndian.Uint16(raw[28:30]))
	comp := binary.LittleEndian.Uint32(raw[30:34])
	if w != wantW || h != wantH {
		t.Fatalf("%s dimensions = %dx%d, want %dx%d", path, w, h, wantW, wantH)
	}
	if bpp != 24 || comp != 0 {
		t.Fatalf("%s format = %d-bit compression=%d, want 24-bit BI_RGB(0)", path, bpp, comp)
	}
}

func TestCheckLatestFallsBackToWebRedirectOnAPI403AndVerifiesDownload(t *testing.T) {
	installerBytes := []byte("MZ-fake-tejonmap-vpn-fallback-setup-binary")
	sum := sha256.Sum256(installerBytes)
	expectedHex := hex.EncodeToString(sum[:])
	checksumsBody := expectedHex + "  TejonMap-2.8.1-windows-amd64-setup.exe\n"

	client, sign := newSignedTestClient(t)
	checksumsSig := sign(checksumsBody)
	client.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.String() {
			case "https://api.github.com/repos/MscottB/TejonMap/releases/latest":
				return makeResponse(http.StatusForbidden, `{"message":"API rate limit exceeded"}`, map[string]string{
					"X-RateLimit-Remaining": "0",
				}), nil
			case "https://github.com/MscottB/TejonMap/releases/latest":
				return makeResponse(http.StatusFound, "", map[string]string{
					"Location": "https://github.com/MscottB/TejonMap/releases/tag/v2.8.1",
				}), nil
			case "https://github.com/MscottB/TejonMap/releases/download/v2.8.1/SHA256SUMS.txt":
				return makeResponse(http.StatusOK, checksumsBody, nil), nil
			case "https://github.com/MscottB/TejonMap/releases/download/v2.8.1/SHA256SUMS.txt.sig":
				return makeResponse(http.StatusOK, checksumsSig, nil), nil
			case "https://github.com/MscottB/TejonMap/releases/download/v2.8.1/TejonMap-2.8.1-windows-amd64-setup.exe":
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        make(http.Header),
					Body:          io.NopCloser(bytes.NewReader(installerBytes)),
					ContentLength: int64(len(installerBytes)),
				}, nil
			default:
				return makeResponse(http.StatusNotFound, "not found", nil), nil
			}
		}),
	}

	rel, err := client.CheckLatest(context.Background(), "2.7.0", "es")
	if err != nil {
		t.Fatalf("CheckLatest should fall back to web redirect on HTTP 403, got error: %v", err)
	}
	if !rel.UpdateAvailable || rel.LatestVersion != "2.8.1" {
		t.Fatalf("unexpected fallback ReleaseInfo: %+v", rel)
	}
	if rel.InstallerName != "TejonMap-2.8.1-windows-amd64-setup.exe" {
		t.Fatalf("unexpected InstallerName: %q", rel.InstallerName)
	}
	if rel.ChecksumsURL != "https://github.com/MscottB/TejonMap/releases/download/v2.8.1/SHA256SUMS.txt" {
		t.Fatalf("unexpected ChecksumsURL: %q", rel.ChecksumsURL)
	}

	dl, err := client.DownloadAndVerify(context.Background(), rel, nil)
	if err != nil {
		t.Fatalf("DownloadAndVerify after web fallback failed: %v", err)
	}
	if dl.SHA256 != expectedHex {
		t.Fatalf("got sha256=%q, want %q", dl.SHA256, expectedHex)
	}
}

func TestCheckLatestWebFallbackRejectsUntrustedRedirect(t *testing.T) {
	client := NewClient()
	client.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if req.URL.Host == "api.github.com" {
				return makeResponse(http.StatusForbidden, "rate limited", nil), nil
			}
			return makeResponse(http.StatusFound, "", map[string]string{
				"Location": "https://evil.example.com/releases/tag/v9.9.9",
			}), nil
		}),
	}

	_, err := client.CheckLatest(context.Background(), "2.7.0", "es")
	if err == nil || !errors.Is(err, ErrUntrustedURL) {
		t.Fatalf("expected ErrUntrustedURL on untrusted web fallback redirect, got %v", err)
	}
}

func TestCheckLatestReturnsClearErrorWhenAPIAndFallbackFail(t *testing.T) {
	client := NewClient()
	client.HTTPClient = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return makeResponse(http.StatusForbidden, "blocked by proxy", nil), nil
		}),
	}

	_, err := client.CheckLatest(context.Background(), "2.7.0", "es")
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") || !strings.Contains(err.Error(), "fallback web check failed") {
		t.Fatalf("expected combined HTTP 403 + fallback error, got %v", err)
	}
}

func TestNSISInstallerScriptHasUTF8BOMAndBuildScriptPassesInputCharset(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	nsiBytes, err := os.ReadFile(filepath.Join(repoRoot, "build", "windows", "installer", "tejonmap.nsi"))
	if err != nil {
		t.Fatalf("read tejonmap.nsi: %v", err)
	}
	if len(nsiBytes) < 3 || nsiBytes[0] != 0xEF || nsiBytes[1] != 0xBB || nsiBytes[2] != 0xBF {
		t.Fatalf("tejonmap.nsi must start with UTF-8 BOM (EF BB BF) so NSIS renders Spanish accents without mojibake")
	}
	nsiText := string(nsiBytes[3:])
	for _, want := range []string{
		`tejonmap.ico`,
		`ExecShell "open" "$INSTDIR\TejonMap.exe"`,
		`SetShellVarContext current`,
		`MUI_FINISHPAGE_RUN_FUNCTION "LaunchTejonMap"`,
	} {
		if !strings.Contains(nsiText, want) {
			t.Errorf("tejonmap.nsi missing expected hardening directive %q", want)
		}
	}

	buildPS1, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "build.ps1"))
	if err != nil {
		t.Fatalf("read scripts/build.ps1: %v", err)
	}
	if !strings.Contains(string(buildPS1), `"/INPUTCHARSET", "UTF8"`) {
		t.Errorf("scripts/build.ps1 must pass /INPUTCHARSET UTF8 to makensis")
	}
}

func TestEmbeddedReleasePublicKeyValidAndSPKILayout(t *testing.T) {
	pub, err := EmbeddedReleasePublicKey()
	if err != nil {
		t.Fatalf("EmbeddedReleasePublicKey: %v", err)
	}
	if len(pub) != ed25519.PublicKeySize {
		t.Fatalf("public key len = %d, want %d", len(pub), ed25519.PublicKeySize)
	}
	spkiDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("MarshalPKIXPublicKey: %v", err)
	}
	if len(spkiDER) != 44 {
		t.Fatalf("Ed25519 SPKI DER length = %d, want 44", len(spkiDER))
	}
	if !bytes.Equal(spkiDER[len(spkiDER)-32:], pub) {
		t.Fatalf("trailing 32 bytes of SPKI DER do not match raw Ed25519 public key")
	}
}

func TestDownloadAndVerifyEnforcesEd25519Signature(t *testing.T) {
	installerBytes := []byte("attacker-rebuilt-setup-exe")
	sum := sha256.Sum256(installerBytes)
	attackerHex := hex.EncodeToString(sum[:])
	attackerSums := attackerHex + "  TejonMap-2.30.0-windows-amd64-setup.exe\n"

	baseRel := ReleaseInfo{
		CurrentVersion:  "2.29.0",
		LatestVersion:   "2.30.0",
		InstallerName:   "TejonMap-2.30.0-windows-amd64-setup.exe",
		InstallerURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.30.0/TejonMap-2.30.0-windows-amd64-setup.exe",
		ChecksumsURL:    "https://github.com/MscottB/TejonMap/releases/download/v2.30.0/SHA256SUMS.txt",
		ChecksumsSigURL: "https://github.com/MscottB/TejonMap/releases/download/v2.30.0/SHA256SUMS.txt.sig",
	}

	t.Run("missing_sig_url_fails_closed_without_downloading_installer", func(t *testing.T) {
		client, _ := newSignedTestClient(t)
		installerFetched := false
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, ".exe") {
					installerFetched = true
				}
				return makeResponse(http.StatusOK, attackerSums, nil), nil
			}),
		}
		rel := baseRel
		rel.ChecksumsSigURL = ""
		_, err := client.DownloadAndVerify(context.Background(), rel, nil)
		if !errors.Is(err, ErrSignatureMissing) {
			t.Fatalf("expected ErrSignatureMissing, got %v", err)
		}
		if installerFetched {
			t.Fatalf("installer must not be downloaded when signature URL is missing")
		}
	})

	t.Run("http_404_on_sig_returns_ErrSignatureMissing", func(t *testing.T) {
		client, _ := newSignedTestClient(t)
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt") {
					return makeResponse(http.StatusOK, attackerSums, nil), nil
				}
				return makeResponse(http.StatusNotFound, "not found", nil), nil
			}),
		}
		_, err := client.DownloadAndVerify(context.Background(), baseRel, nil)
		if !errors.Is(err, ErrSignatureMissing) {
			t.Fatalf("expected ErrSignatureMissing on 404, got %v", err)
		}
	})

	t.Run("tampered_checksums_and_matching_installer_rejected_before_download", func(t *testing.T) {
		client, sign := newSignedTestClient(t)
		origSums := strings.Repeat("b", 64) + "  TejonMap-2.30.0-windows-amd64-setup.exe\n"
		origSig := sign(origSums)
		installerFetched := false
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch {
				case strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt"):
					return makeResponse(http.StatusOK, attackerSums, nil), nil
				case strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt.sig"):
					return makeResponse(http.StatusOK, origSig, nil), nil
				default:
					installerFetched = true
					return makeResponse(http.StatusOK, string(installerBytes), nil), nil
				}
			}),
		}
		_, err := client.DownloadAndVerify(context.Background(), baseRel, nil)
		if !errors.Is(err, ErrSignatureInvalid) {
			t.Fatalf("expected ErrSignatureInvalid for tampered SHA256SUMS.txt, got %v", err)
		}
		if installerFetched {
			t.Fatalf("installer must never be downloaded when SHA256SUMS.txt signature fails")
		}
	})

	t.Run("wrong_signing_key_rejected", func(t *testing.T) {
		client, _ := newSignedTestClient(t)
		_, otherPriv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("generate other key: %v", err)
		}
		wrongSig := base64.StdEncoding.EncodeToString(ed25519.Sign(otherPriv, []byte(attackerSums))) + "\n"
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt") {
					return makeResponse(http.StatusOK, attackerSums, nil), nil
				}
				return makeResponse(http.StatusOK, wrongSig, nil), nil
			}),
		}
		_, err = client.DownloadAndVerify(context.Background(), baseRel, nil)
		if !errors.Is(err, ErrSignatureInvalid) {
			t.Fatalf("expected ErrSignatureInvalid for wrong signing key, got %v", err)
		}
	})

	t.Run("corrupt_base64_signature_rejected", func(t *testing.T) {
		client, _ := newSignedTestClient(t)
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt") {
					return makeResponse(http.StatusOK, attackerSums, nil), nil
				}
				return makeResponse(http.StatusOK, "not-valid-base64!!!\n", nil), nil
			}),
		}
		_, err := client.DownloadAndVerify(context.Background(), baseRel, nil)
		if !errors.Is(err, ErrSignatureInvalid) {
			t.Fatalf("expected ErrSignatureInvalid for corrupt base64, got %v", err)
		}
	})

	t.Run("untrusted_redirect_on_sig_rejected", func(t *testing.T) {
		client, _ := newSignedTestClient(t)
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt") {
					return makeResponse(http.StatusOK, attackerSums, nil), nil
				}
				return makeResponse(http.StatusFound, "", map[string]string{
					"Location": "https://evil.example.com/SHA256SUMS.txt.sig",
				}), nil
			}),
		}
		_, err := client.DownloadAndVerify(context.Background(), baseRel, nil)
		if !errors.Is(err, ErrUntrustedURL) {
			t.Fatalf("expected ErrUntrustedURL on untrusted sig redirect, got %v", err)
		}
	})
}

func TestUpdaterRejectsVersionReplayAndSuffixFallbackF42(t *testing.T) {
	oldBytes := []byte("MZ-signed-old-2.30.0-installer")
	sum := sha256.Sum256(oldBytes)
	oldHex := hex.EncodeToString(sum[:])
	oldSums := oldHex + "  TejonMap-2.30.0-windows-amd64-setup.exe\n"

	t.Run("check_latest_rejects_mismatched_version_setup_asset", func(t *testing.T) {
		client, sign := newSignedTestClient(t)
		oldSig := sign(oldSums)
		const replayJSON = `{
			"tag_name": "v99.0.0",
			"body": "### Español\n- Fake replay.\n\n### English\n- Fake replay.",
			"html_url": "https://github.com/MscottB/TejonMap/releases/tag/v99.0.0",
			"draft": false,
			"prerelease": false,
			"published_at": "2026-12-17T10:00:00Z",
			"assets": [
				{
					"name": "TejonMap-2.30.0-windows-amd64-setup.exe",
					"size": 30,
					"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v99.0.0/TejonMap-2.30.0-windows-amd64-setup.exe"
				},
				{
					"name": "SHA256SUMS.txt",
					"size": 100,
					"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v99.0.0/SHA256SUMS.txt"
				},
				{
					"name": "SHA256SUMS.txt.sig",
					"size": 89,
					"browser_download_url": "https://github.com/MscottB/TejonMap/releases/download/v99.0.0/SHA256SUMS.txt.sig"
				}
			]
		}`
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case "https://api.github.com/repos/MscottB/TejonMap/releases/latest":
					return makeResponse(http.StatusOK, replayJSON, nil), nil
				case "https://github.com/MscottB/TejonMap/releases/download/v99.0.0/SHA256SUMS.txt":
					return makeResponse(http.StatusOK, oldSums, nil), nil
				case "https://github.com/MscottB/TejonMap/releases/download/v99.0.0/SHA256SUMS.txt.sig":
					return makeResponse(http.StatusOK, oldSig, nil), nil
				default:
					return makeResponse(http.StatusOK, string(oldBytes), nil), nil
				}
			}),
		}

		rel, err := client.CheckLatest(context.Background(), "2.33.1", "es")
		if err != nil {
			t.Fatalf("CheckLatest: %v", err)
		}
		if rel.InstallerName != "" || rel.InstallerURL != "" {
			t.Fatalf("F42: CheckLatest must NOT accept older version installer %q for v99.0.0", rel.InstallerName)
		}
	})

	t.Run("download_and_verify_rejects_installer_version_mismatch", func(t *testing.T) {
		client, sign := newSignedTestClient(t)
		oldSig := sign(oldSums)
		fetchedInstaller := false
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt") {
					return makeResponse(http.StatusOK, oldSums, nil), nil
				}
				if strings.HasSuffix(req.URL.Path, "SHA256SUMS.txt.sig") {
					return makeResponse(http.StatusOK, oldSig, nil), nil
				}
				fetchedInstaller = true
				return makeResponse(http.StatusOK, string(oldBytes), nil), nil
			}),
		}

		_, err := client.DownloadAndVerify(context.Background(), ReleaseInfo{
			CurrentVersion:  "2.33.1",
			LatestVersion:   "99.0.0",
			InstallerName:   "TejonMap-2.30.0-windows-amd64-setup.exe",
			InstallerURL:    "https://github.com/MscottB/TejonMap/releases/download/v99.0.0/TejonMap-2.30.0-windows-amd64-setup.exe",
			ChecksumsURL:    "https://github.com/MscottB/TejonMap/releases/download/v99.0.0/SHA256SUMS.txt",
			ChecksumsSigURL: "https://github.com/MscottB/TejonMap/releases/download/v99.0.0/SHA256SUMS.txt.sig",
		}, nil)
		if !errors.Is(err, ErrInstallerMissing) {
			t.Fatalf("F42: expected ErrInstallerMissing for mismatched installer version, got %v", err)
		}
		if fetchedInstaller {
			t.Fatalf("F42: installer must not be downloaded when its name does not match LatestVersion")
		}
	})
}

func TestCheckLatestWebRedirectFallbackExtractsReleaseNotesAndDate(t *testing.T) {
	const releaseHTML = `<!DOCTYPE html><html><body>
<relative-time datetime="2026-12-26T00:46:25Z">Dec 26, 2026</relative-time>
<div data-pjax="true" data-test-selector="body-content" data-view-component="true" class="markdown-body tmp-my-3">
<h3>Español</h3>
<ul>
<li><strong>Dueños visibles:</strong> acceso real y <code>DENY</code>.</li>
</ul>
<h3>English</h3>
<ul>
<li><strong>Visible owners:</strong> real access and <code>DENY</code>.</li>
</ul>
</div>
</body></html>`

	t.Run("extracts_localized_notes_and_date", func(t *testing.T) {
		client := NewClient()
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case "https://api.github.com/repos/MscottB/TejonMap/releases/latest":
					return makeResponse(http.StatusForbidden, `{"message":"API rate limit exceeded"}`, nil), nil
				case "https://github.com/MscottB/TejonMap/releases/latest":
					return makeResponse(http.StatusFound, "", map[string]string{
						"Location": "https://github.com/MscottB/TejonMap/releases/tag/v2.40.5",
					}), nil
				case "https://github.com/MscottB/TejonMap/releases/tag/v2.40.5":
					return makeResponse(http.StatusOK, releaseHTML, nil), nil
				default:
					return makeResponse(http.StatusNotFound, "not found", nil), nil
				}
			}),
		}

		esRel, err := client.CheckLatest(context.Background(), "2.40.4", "es")
		if err != nil {
			t.Fatalf("CheckLatest(es) failed: %v", err)
		}
		if !esRel.UpdateAvailable || esRel.LatestVersion != "2.40.5" {
			t.Fatalf("unexpected es ReleaseInfo: %+v", esRel)
		}
		if !strings.Contains(esRel.ReleaseNotes, "Dueños visibles:") || strings.Contains(esRel.ReleaseNotes, "Visible owners") {
			t.Fatalf("expected Spanish notes only, got %q", esRel.ReleaseNotes)
		}
		if strings.Contains(esRel.ReleaseNotes, "<") || strings.Contains(esRel.ReleaseNotes, ">") {
			t.Fatalf("expected HTML tags stripped from notes, got %q", esRel.ReleaseNotes)
		}
		if esRel.PublishedAt != "2026-12-26T00:46:25Z" {
			t.Fatalf("expected PublishedAt=2026-12-26T00:46:25Z, got %q", esRel.PublishedAt)
		}

		enRel, err := client.CheckLatest(context.Background(), "2.40.4", "en")
		if err != nil {
			t.Fatalf("CheckLatest(en) failed: %v", err)
		}
		if !strings.Contains(enRel.ReleaseNotes, "Visible owners:") || strings.Contains(enRel.ReleaseNotes, "Dueños visibles") {
			t.Fatalf("expected English notes only, got %q", enRel.ReleaseNotes)
		}
	})

	t.Run("html_fetch_error_is_fail_soft", func(t *testing.T) {
		client := NewClient()
		client.HTTPClient = &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				switch req.URL.String() {
				case "https://api.github.com/repos/MscottB/TejonMap/releases/latest":
					return makeResponse(http.StatusForbidden, "rate limited", nil), nil
				case "https://github.com/MscottB/TejonMap/releases/latest":
					return makeResponse(http.StatusFound, "", map[string]string{
						"Location": "https://github.com/MscottB/TejonMap/releases/tag/v2.40.5",
					}), nil
				case "https://github.com/MscottB/TejonMap/releases/tag/v2.40.5":
					return makeResponse(http.StatusInternalServerError, "oops", nil), nil
				default:
					return makeResponse(http.StatusNotFound, "not found", nil), nil
				}
			}),
		}

		rel, err := client.CheckLatest(context.Background(), "2.40.4", "es")
		if err != nil {
			t.Fatalf("expected fail-soft success when HTML fetch returns 500, got %v", err)
		}
		if !rel.UpdateAvailable || rel.LatestVersion != "2.40.5" || rel.ReleaseNotes != "" {
			t.Fatalf("unexpected fail-soft ReleaseInfo: %+v", rel)
		}
	})
}
