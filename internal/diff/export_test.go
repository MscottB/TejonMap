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
	if !strings.Contains(md, "IP_01") || !strings.Contains(md, "IP_02") || !strings.Contains(md, "```diff") {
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
	if parsed.Left.ServerName != "IP_01" || parsed.Right.ServerName != "IP_02" {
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
	if !strings.Contains(mdEs, "## Aplicaciones impactadas (1)") || strings.Contains(mdEs, "10.18.18.147") || !strings.Contains(mdEs, "IP_01") {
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

func TestDiffExportFourFormatsZeroLeaksA6(t *testing.T) {
	rep := DiffReport{
		GeneratedAt: "2026-12-16T10:00:00Z",
		Left: DiffSideRef{
			Kind: SideKindBaseline, Label: "Antes SQL-DELETED-01 10.66.77.88",
			ServerName: "SQL-DELETED-01", DatabaseName: "ERP",
		},
		Right: DiffSideRef{
			Kind: SideKindCurrentDB, Label: "Actual SQL-LIVE-02",
			ServerName: "SQL-LIVE-02", DatabaseName: "ERP",
		},
		Summary: DiffSummary{TotalChanges: 3, BreakingCount: 1, WarningCount: 1, InfoCount: 1, RoutinesModified: 1, PermissionsAdded: 1},
		Routines: []RoutineDiff{{
			Key: "dbo.sp_Sync", RoutineType: "procedure", Change: ChangeModified, Severity: SeverityWarning,
			SignatureBefore: "(@srv NVARCHAR(50) = 'SQL-DELETED-01')",
			SignatureAfter:  "(@srv NVARCHAR(50) = 'SQL-LIVE-02')",
			Hunks: []DiffLine{
				{Kind: "context", Text: "-- Migrando consulta desde servidor vinculado HRSRV"},
				{Kind: "remove", Text: "SELECT * FROM OPENQUERY(HRSRV, 'SELECT 1') -- 10.66.77.88"},
				{Kind: "add", Text: "EXECUTE AS USER = 'CORP\\jperez'; -- jperez@empresa.cl"},
			},
		}},
		Permissions: []PermissionDiff{{
			Change: ChangeAdded, Severity: SeverityBreaking, PrincipalName: "CORP\\jperez",
			ScopeType: "DATABASE", ObjectName: "ERP", PermissionName: "CONTROL", StateAfter: "GRANT",
		}},
		RoleMemberships: []RoleMembershipDiff{{
			Change: ChangeAdded, Severity: SeverityWarning, MemberName: "svc_erp_old", RoleName: "rol_erp_priv", Scope: "database",
		}},
		ImpactedApps: []ImpactedApplication{{
			Name: "Portal SQL-LIVE-02", Owner: "jperez@empresa.cl", Criticality: "high", MatchScope: "server",
			MatchedAssets: []string{"SQL-LIVE-02 / ERP"},
		}},
	}

	opts := RenderOptions{Locale: "es", RedactHosts: true}
	md := RenderMarkdown(rep, opts)
	htmlOut := RenderHTML(rep, opts)
	aiOut := BuildAIContextSnippet(rep, opts)
	jsonOut, err := RenderJSON(rep, opts)
	if err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}

	leaks := []string{
		"SQL-DELETED-01", "SQL-LIVE-02", "10.66.77.88", "HRSRV",
		"CORP\\jperez", "jperez@empresa.cl", "svc_erp_old", "rol_erp_priv",
	}
	for name, out := range map[string]string{
		"markdown":    md,
		"html":        htmlOut,
		"json":        jsonOut,
		"ai_markdown": aiOut,
	} {
		for _, bad := range leaks {
			if strings.Contains(strings.ToLower(out), strings.ToLower(bad)) {
				t.Fatalf("A6 format %s leaked %q:\n%s", name, bad, out)
			}
		}
	}
}
