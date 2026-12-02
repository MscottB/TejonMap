package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestAIParseAndInferWithMockServer(t *testing.T) {
	t.Run("disabled config returns error without HTTP call", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		_, err := InferDescriptions(context.Background(), ProviderConfig{
			Enabled:    false,
			ProviderID: "openai",
			BaseURL:    srv.URL,
			Model:      "gpt-4o-mini",
		}, "sk-test-key", "TABLE dbo.orders (id INT, status VARCHAR(20))")
		if err == nil {
			t.Fatal("expected error when ProviderConfig.Enabled is false, got nil")
		}
		if calls.Load() != 0 {
			t.Fatalf("expected 0 HTTP calls when disabled, got %d", calls.Load())
		}
	})

	t.Run("BuildManualInferencePrompt includes conditional and SP-derived rule instructions", func(t *testing.T) {
		payload := "CREATE PROCEDURE dbo.sp_close_order AS UPDATE o SET o.status = 'CLOSED' FROM dbo.orders o"
		prompt := BuildManualInferencePrompt(payload)

		required := []string{
			"CASE WHEN",
			"IF",
			"trigger",
			"UPDATE ... SET ... FROM",
			"target_kind",
			"target_key",
			"<server_id>/<database>/<schema>.<table>",
			"<server_id>/<database>/<schema>.<table>.<column>",
			"<server_id>/<database>/<schema>.<routine>",
			"notes",
			payload,
		}
		for _, needle := range required {
			if !strings.Contains(strings.ToLower(prompt), strings.ToLower(needle)) {
				t.Fatalf("prompt missing required instruction %q:\n%s", needle, prompt)
			}
		}
	})

	t.Run("ParseAnnotationDraftsJSON handles markdown fences and validates fields", func(t *testing.T) {
		fenced := "Here are the inferred rules:\n```json\n[\n" +
			`  {"target_kind":"column","target_key":"dbo.orders.status","notes":"Set to CLOSED by sp_close_order via UPDATE ... SET ... FROM when invoice_paid=1"},` + "\n" +
			`  {"target_kind":"object","target_key":"dbo.orders","notes":"Core order header table"}` + "\n" +
			"]\n```\n"
		drafts, err := ParseAnnotationDraftsJSON(fenced)
		if err != nil {
			t.Fatalf("ParseAnnotationDraftsJSON fenced failed: %v", err)
		}
		if len(drafts) != 2 {
			t.Fatalf("expected 2 drafts, got %d", len(drafts))
		}
		if drafts[0].TargetKind != "column" || drafts[0].TargetKey != "dbo.orders.status" {
			t.Fatalf("unexpected first draft: %+v", drafts[0])
		}

		// Plain fence without json tag
		plainFence := "```\n" + `[{"target_kind":"routine","target_key":"dbo.sp_close_order","notes":"Closes orders"}]` + "\n```"
		drafts, err = ParseAnnotationDraftsJSON(plainFence)
		if err != nil {
			t.Fatalf("ParseAnnotationDraftsJSON plain fence failed: %v", err)
		}
		if len(drafts) != 1 || drafts[0].TargetKind != "routine" {
			t.Fatalf("unexpected plain fence result: %+v", drafts)
		}

		// Validation failures
		invalidInputs := []string{
			`not json`,
			`[{"target_kind":"","target_key":"dbo.orders","notes":"missing kind"}]`,
			`[{"target_kind":"object","target_key":"   ","notes":"missing key"}]`,
			`[{"target_kind":"object","target_key":"dbo.orders","notes":""}]`,
		}
		for _, bad := range invalidInputs {
			if _, err := ParseAnnotationDraftsJSON(bad); err == nil {
				t.Fatalf("expected validation error for input %q", bad)
			}
		}
	})

	t.Run("InferDescriptions sends OpenAI-compatible request and parses fenced response", func(t *testing.T) {
		var gotAuth string
		var gotPath string
		var gotBody string

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			raw, _ := io.ReadAll(r.Body)
			gotBody = string(raw)

			w.Header().Set("Content-Type", "application/json")
			resp := map[string]any{
				"choices": []map[string]any{
					{
						"message": map[string]any{
							"role": "assistant",
							"content": "```json\n" +
								`[{"target_kind":"column","target_key":"dbo.orders.tier","notes":"Derived via CASE WHEN total > 1000 THEN 'VIP' ELSE 'STD' END"}]` +
								"\n```",
						},
					},
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		}))
		defer srv.Close()

		drafts, err := InferDescriptions(context.Background(), ProviderConfig{
			Enabled:    true,
			ProviderID: "openai",
			BaseURL:    srv.URL + "/v1",
			Model:      "gpt-4o-mini",
		}, "sk-secret-token", "TABLE dbo.orders (tier VARCHAR(10))")
		if err != nil {
			t.Fatalf("InferDescriptions failed: %v", err)
		}
		if gotPath != "/v1/chat/completions" {
			t.Fatalf("expected path /v1/chat/completions, got %q", gotPath)
		}
		if gotAuth != "Bearer sk-secret-token" {
			t.Fatalf("expected Bearer auth header, got %q", gotAuth)
		}
		if !strings.Contains(gotBody, "CASE WHEN") || !strings.Contains(gotBody, "UPDATE ... SET ... FROM") {
			t.Fatalf("expected request body to include conditional-rule prompt instructions, got: %s", gotBody)
		}
		if len(drafts) != 1 || drafts[0].TargetKey != "dbo.orders.tier" {
			t.Fatalf("unexpected drafts: %+v", drafts)
		}
	})

	t.Run("InferDescriptions omits Authorization header when apiKey is empty for Ollama", func(t *testing.T) {
		hasAuthHeader := false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := r.Header["Authorization"]; ok {
				hasAuthHeader = true
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"[{\"target_kind\":\"object\",\"target_key\":\"public.users\",\"notes\":\"User accounts\"}]"}}]}`))
		}))
		defer srv.Close()

		drafts, err := InferDescriptions(context.Background(), ProviderConfig{
			Enabled:    true,
			ProviderID: "ollama",
			BaseURL:    srv.URL + "/v1",
			Model:      "llama3.1",
		}, "", "TABLE public.users (id INT)")
		if err != nil {
			t.Fatalf("InferDescriptions for Ollama failed: %v", err)
		}
		if hasAuthHeader {
			t.Fatal("expected Authorization header to be omitted when apiKey is empty")
		}
		if len(drafts) != 1 || drafts[0].TargetKey != "public.users" {
			t.Fatalf("unexpected drafts: %+v", drafts)
		}
	})

	t.Run("InferDescriptions HTTP error does not leak apiKey", func(t *testing.T) {
		secretKey := "sk-super-secret-api-key-12345"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}))
		defer srv.Close()

		_, err := InferDescriptions(context.Background(), ProviderConfig{
			Enabled:    true,
			ProviderID: "openai",
			BaseURL:    srv.URL,
			Model:      "gpt-4o-mini",
		}, secretKey, "context")
		if err == nil {
			t.Fatal("expected error on 401 response")
		}
		if strings.Contains(err.Error(), secretKey) {
			t.Fatalf("error leaked API key: %v", err)
		}
	})

	t.Run("InferDescriptions allows http://localhost and rejects remote http://", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"[{\"target_kind\":\"object\",\"target_key\":\"dbo.t\",\"notes\":\"ok\"}]"}}]}`))
		}))
		defer srv.Close()

		localhostURL := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
		drafts, err := InferDescriptions(context.Background(), ProviderConfig{
			Enabled:    true,
			ProviderID: "ollama",
			BaseURL:    localhostURL + "/v1",
			Model:      "llama3.1",
		}, "", "TABLE dbo.t (id INT)")
		if err != nil {
			t.Fatalf("expected http://localhost to be allowed, got: %v", err)
		}
		if len(drafts) != 1 || drafts[0].TargetKey != "dbo.t" {
			t.Fatalf("unexpected drafts: %+v", drafts)
		}

		_, err = InferDescriptions(context.Background(), ProviderConfig{
			Enabled:    true,
			ProviderID: "openai",
			BaseURL:    "http://api.openai.com/v1",
			Model:      "gpt-4o-mini",
		}, "sk-test", "TABLE dbo.t (id INT)")
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), "https") {
			t.Fatalf("expected HTTPS error for remote http://, got: %v", err)
		}
	})
}

func TestAIBaseURLValidation(t *testing.T) {
	allowed := []string{
		"https://api.openai.com/v1",
		"https://generativelanguage.googleapis.com/v1beta/openai/",
		"http://localhost:11434/v1",
		"http://127.0.0.1:11434/v1",
		"http://[::1]:11434/v1",
	}
	for _, raw := range allowed {
		if _, err := validateBaseURL(raw); err != nil {
			t.Fatalf("expected %q to be allowed, got error: %v", raw, err)
		}
	}

	rejected := []string{
		"",
		"http://api.openai.com/v1",
		"http://10.0.0.5:11434/v1",
		"ftp://api.openai.com/v1",
		"://bad-url",
	}
	for _, raw := range rejected {
		if _, err := validateBaseURL(raw); err == nil {
			t.Fatalf("expected %q to be rejected, got nil", raw)
		}
	}

	_, err := InferDescriptions(context.Background(), ProviderConfig{
		Enabled:    true,
		ProviderID: "openai",
		BaseURL:    "http://api.openai.com/v1",
		Model:      "gpt-4o-mini",
	}, "sk-secret-do-not-leak", "TABLE dbo.t (id INT)")
	if err == nil {
		t.Fatal("expected InferDescriptions to reject remote http:// URL")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "https") {
		t.Fatalf("expected error mentioning HTTPS requirement, got: %v", err)
	}
	if strings.Contains(err.Error(), "sk-secret-do-not-leak") {
		t.Fatalf("error leaked apiKey: %v", err)
	}
}
