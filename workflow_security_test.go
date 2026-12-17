package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tejonmap/internal/updater"
)

var (
	workflowUsesRe = regexp.MustCompile(`(?m)^\s*(?:-\s*)?uses:\s*([^\s#]+)`)
	pinnedSHARe    = regexp.MustCompile(`@[0-9a-f]{40}$`)
)

func extractWorkflowJobBlock(content, jobName string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	header := "  " + jobName + ":"
	start := -1
	for i, line := range lines {
		if strings.TrimRight(line, " \t") == header {
			start = i
			break
		}
	}
	if start < 0 {
		return ""
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		l := lines[i]
		if l == "" || strings.HasPrefix(l, "    ") || strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		if strings.HasPrefix(l, "  ") && !strings.HasPrefix(l, "   ") && strings.Contains(l, ":") {
			end = i
			break
		}
		if !strings.HasPrefix(l, " ") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}

func TestWorkflowSecurityHardening(t *testing.T) {
	// 1. Every GitHub Action across .github/workflows/*.yml must be pinned to a full 40-hex commit SHA.
	wfFiles, err := filepath.Glob(filepath.Join(".github", "workflows", "*.yml"))
	if err != nil || len(wfFiles) == 0 {
		t.Fatalf("expected workflow files under .github/workflows, err=%v count=%d", err, len(wfFiles))
	}
	for _, wf := range wfFiles {
		raw, err := os.ReadFile(wf)
		if err != nil {
			t.Fatalf("read %s: %v", wf, err)
		}
		matches := workflowUsesRe.FindAllStringSubmatch(string(raw), -1)
		if len(matches) == 0 {
			t.Fatalf("expected at least one uses: directive in %s", wf)
		}
		for _, m := range matches {
			ref := strings.TrimSpace(m[1])
			if strings.HasPrefix(ref, "./") {
				continue
			}
			if !pinnedSHARe.MatchString(ref) {
				t.Errorf("%s uses unpinned action %q (must be pinned to a 40-hex commit SHA)", wf, ref)
			}
		}
	}

	// 2. release.yml: build-windows must hold only contents: read (zero signing/attestation permissions);
	// publish must be isolated from npm/choco/checkout, verify SHA256SUMS.txt, and run attestation.
	relRaw, err := os.ReadFile(filepath.Join(".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatalf("read release.yml: %v", err)
	}
	rel := strings.ReplaceAll(string(relRaw), "\r\n", "\n")
	if !strings.Contains(rel, "\npermissions: {}\n") {
		t.Errorf("release.yml must declare top-level permissions: {}")
	}

	buildJob := extractWorkflowJobBlock(rel, "build-windows")
	if buildJob == "" {
		t.Fatalf("release.yml missing build-windows job")
	}
	for _, forbidden := range []string{"id-token: write", "attestations: write", "contents: write", "actions/attest-build-provenance", "RELEASE_SIGNING_KEY"} {
		if strings.Contains(buildJob, forbidden) {
			t.Errorf("release.yml build-windows job must NOT contain %q", forbidden)
		}
	}
	if !strings.Contains(buildJob, "contents: read") {
		t.Errorf("release.yml build-windows job must declare contents: read")
	}

	publishJob := extractWorkflowJobBlock(rel, "publish")
	if publishJob == "" {
		t.Fatalf("release.yml missing publish job")
	}
	for _, required := range []string{
		"contents: write",
		"id-token: write",
		"attestations: write",
		"sha256sum -c",
		"actions/attest-build-provenance@",
		"secrets.RELEASE_SIGNING_KEY",
		`EXPECTED_RELEASE_PUBKEY_B64: "` + updater.EmbeddedReleasePublicKeyBase64 + `"`,
		"SHA256SUMS.txt.sig",
		"openssl pkeyutl -sign",
		"openssl pkeyutl -verify",
	} {
		if !strings.Contains(publishJob, required) {
			t.Errorf("release.yml publish job must contain %q", required)
		}
	}
	for _, forbidden := range []string{"npm ci", "choco ", "actions/checkout@"} {
		if strings.Contains(publishJob, forbidden) {
			t.Errorf("release.yml publish job must NOT execute %q", forbidden)
		}
	}

	// 3. pages.yml: top-level permissions: {}, build job has no write permissions, deploy job holds pages/id-token write.
	pagesRaw, err := os.ReadFile(filepath.Join(".github", "workflows", "pages.yml"))
	if err != nil {
		t.Fatalf("read pages.yml: %v", err)
	}
	pages := strings.ReplaceAll(string(pagesRaw), "\r\n", "\n")
	if !strings.Contains(pages, "\npermissions: {}\n") {
		t.Errorf("pages.yml must declare top-level permissions: {}")
	}
	pagesBuild := extractWorkflowJobBlock(pages, "build")
	if pagesBuild == "" {
		t.Fatalf("pages.yml missing build job")
	}
	for _, forbidden := range []string{"pages: write", "id-token: write", "contents: write"} {
		if strings.Contains(pagesBuild, forbidden) {
			t.Errorf("pages.yml build job must NOT contain %q", forbidden)
		}
	}
	pagesDeploy := extractWorkflowJobBlock(pages, "deploy")
	if pagesDeploy == "" {
		t.Fatalf("pages.yml missing deploy job")
	}
	for _, required := range []string{"pages: write", "id-token: write"} {
		if !strings.Contains(pagesDeploy, required) {
			t.Errorf("pages.yml deploy job must contain %q", required)
		}
	}
}
