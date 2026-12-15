package diff

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRenderMarkdownJSONHTMLAndAISnippet(t *testing.T) {
	left := baseTestPayload("Sales_DESA")
	right := baseTestPayload("Sales_PROD")
	// Inject XSS-like string in routine definition to verify strict HTML escaping.
	right.Routines[0].Definition = "CREATE PROCEDURE dbo.usp_GetOrders AS SELECT '<script>alert(1)</script>' FROM dbo.Orders;"

	leftRef := DiffSideRef{Kind: SideKindBaseline, ID: "b1", Label: "Pre-deploy", ServerName: "10.18.18.147", Engine: "mssql", DatabaseName: "Sales_DESA"}
	rightRef := DiffSideRef{Kind: SideKindCurrentDB, ID: "db2", ServerName: "10.18.18.200", Engine: "mssql", DatabaseName: "Sales_PROD"}

	rep := Compare(leftRef, left, rightRef, right, DiffOptions{IncludePermissions: true})

	md := RenderMarkdown(rep, RenderOptions{Locale: "es", RedactHosts: true})
	if strings.Contains(md, "10.18.18.147") || strings.Contains(md, "10.18.18.200") {
		t.Fatalf("expected server names redacted in Markdown, got:\n%s", md)
	}
	if !strings.Contains(md, "<SERVER_01>") || !strings.Contains(md, "<SERVER_02>") || !strings.Contains(md, "```diff") {
		t.Fatalf("expected redacted server placeholders and diff fence in Markdown, got:\n%s", md)
	}

	js, err := RenderJSON(rep, RenderOptions{Locale: "en", RedactHosts: true})
	if err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	var parsed DiffReport
	if err := json.Unmarshal([]byte(js), &parsed); err != nil {
		t.Fatalf("invalid exported JSON: %v", err)
	}
	if parsed.Left.ServerName != "<SERVER_01>" || parsed.Right.ServerName != "<SERVER_02>" {
		t.Fatalf("expected redacted servers in JSON, got %s / %s", parsed.Left.ServerName, parsed.Right.ServerName)
	}

	htmlOut := RenderHTML(rep, RenderOptions{Locale: "es", RedactHosts: false})
	if strings.Contains(htmlOut, "<script>alert(1)</script>") {
		t.Fatalf("XSS vulnerability: unescaped <script> tag found in HTML export")
	}
	if !strings.Contains(htmlOut, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("expected escaped script text in HTML export")
	}

	aiBrief := BuildAIContextSnippet(rep, RenderOptions{Locale: "es", RedactHosts: true})
	if !strings.Contains(aiBrief, "0 filas de datos") || strings.Contains(aiBrief, "10.18.18.147") {
		t.Fatalf("unexpected AI brief:\n%s", aiBrief)
	}
}

func TestExportImpactedApplicationsRedactionAndEscaping(t *testing.T) {
	left := baseTestPayload("Sales_DESA")
	right := baseTestPayload("Sales_PROD")
	right.Routines[0].Definition = "CREATE PROCEDURE dbo.usp_GetOrders AS SELECT 1;"

	leftRef := DiffSideRef{Kind: SideKindBaseline, ID: "b1", Label: "Pre", ServerName: "10.18.18.147", Engine: "mssql", DatabaseName: "Sales_DESA"}
	rightRef := DiffSideRef{Kind: SideKindCurrentDB, ID: "db2", ServerName: "10.18.18.200", Engine: "mssql", DatabaseName: "Sales_PROD"}

	rep := Compare(leftRef, left, rightRef, right, DiffOptions{IncludePermissions: false})
	rep.ImpactedApps = []ImpactedApplication{
		{
			ID:            "app-1",
			Name:          "Portal <script>ERP</script>",
			Kind:          "application",
			Criticality:   "critical",
			MatchScope:    "server",
			MatchedAssets: []string{"10.18.18.147", "dbo.usp_GetOrders"},
			BreakingHits:  1,
			WarningHits:   2,
			InfoHits:      0,
		},
	}

	mdEs := RenderMarkdown(rep, RenderOptions{Locale: "es", RedactHosts: true})
	if !strings.Contains(mdEs, "## Aplicaciones impactadas (1)") || strings.Contains(mdEs, "10.18.18.147") || !strings.Contains(mdEs, "<SERVER_01>") {
		t.Fatalf("unexpected ES markdown with impacted apps:\n%s", mdEs)
	}

	mdEn := RenderMarkdown(rep, RenderOptions{Locale: "en", RedactHosts: false})
	if !strings.Contains(mdEn, "## Impacted Applications (1)") || !strings.Contains(mdEn, "Server") {
		t.Fatalf("unexpected EN markdown with impacted apps:\n%s", mdEn)
	}

	htmlOut := RenderHTML(rep, RenderOptions{Locale: "es", RedactHosts: true})
	if strings.Contains(htmlOut, "<script>ERP</script>") {
		t.Fatalf("XSS vulnerability: unescaped app name in HTML export")
	}
	if !strings.Contains(htmlOut, "Aplicaciones impactadas (1)") || !strings.Contains(htmlOut, "&lt;script&gt;ERP&lt;/script&gt;") {
		t.Fatalf("expected escaped impacted apps table in HTML export")
	}

	js, err := RenderJSON(rep, RenderOptions{Locale: "en", RedactHosts: true})
	if err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}
	if strings.Contains(js, "10.18.18.147") || !strings.Contains(js, `"impacted_apps"`) {
		t.Fatalf("unexpected JSON impacted_apps output:\n%s", js)
	}
}
