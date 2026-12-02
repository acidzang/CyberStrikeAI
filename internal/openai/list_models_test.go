package openai

import (
	"context"
	"cyberstrike-ai/internal/config"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestListModelsWithEndpoint_OpenAIV1FallbackAndSuffixStrip(t *testing.T) {
	var seenPaths []string
	var seenAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPaths = append(seenPaths, r.URL.Path)
		seenAuth = r.Header.Get("Authorization")
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{
					{"id": "gpt-4o"},
					{"id": "gpt-4o-mini"},
					{"id": "gpt-4o"},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client := NewClient(&config.OpenAIConfig{
		Provider: "openai_compatible",
		BaseURL:  srv.URL + "/chat/completions",
		APIKey:   "sk-test",
	}, srv.Client(), nil)

	models, resolved, err := client.ListModelsWithEndpoint(context.Background())
	if err != nil {
		t.Fatalf("ListModelsWithEndpoint failed: %v", err)
	}
	wantModels := []string{"gpt-4o", "gpt-4o-mini"}
	if !reflect.DeepEqual(models, wantModels) {
		t.Fatalf("models = %v, want %v", models, wantModels)
	}
	if resolved != srv.URL+"/v1" {
		t.Fatalf("resolved = %q, want %q", resolved, srv.URL+"/v1")
	}
	if seenAuth != "Bearer sk-test" {
		t.Fatalf("Authorization = %q, want %q", seenAuth, "Bearer sk-test")
	}
	wantPaths := []string{"/models", "/v1/models"}
	if !reflect.DeepEqual(seenPaths, wantPaths) {
		t.Fatalf("paths = %v, want %v", seenPaths, wantPaths)
	}
}

func TestListModelsWithEndpoint_Claude(t *testing.T) {
	var gotPath, gotAPIKey, gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{
				{"id": "claude-sonnet-4-20250514"},
				{"id": "claude-3-7-sonnet-20250219"},
			},
		})
	}))
	defer srv.Close()

	client := NewClient(&config.OpenAIConfig{
		Provider: "claude",
		BaseURL:  srv.URL,
		APIKey:   "sk-ant-test",
	}, srv.Client(), nil)

	models, resolved, err := client.ListModelsWithEndpoint(context.Background())
	if err != nil {
		t.Fatalf("ListModelsWithEndpoint failed: %v", err)
	}
	if gotPath != "/v1/models" {
		t.Fatalf("path = %q, want /v1/models", gotPath)
	}
	if gotAPIKey != "sk-ant-test" {
		t.Fatalf("x-api-key = %q, want sk-ant-test", gotAPIKey)
	}
	if gotVersion != "2023-06-01" {
		t.Fatalf("anthropic-version = %q, want 2023-06-01", gotVersion)
	}
	if resolved != srv.URL {
		t.Fatalf("resolved = %q, want %q", resolved, srv.URL)
	}
	want := []string{"claude-3-7-sonnet-20250219", "claude-sonnet-4-20250514"}
	if !reflect.DeepEqual(models, want) {
		t.Fatalf("models = %v, want %v", models, want)
	}
}

func TestListModelsWithEndpoint_KeylessLocalAndCustomHeaders(t *testing.T) {
	var gotAuth, gotCustom string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCustom = r.Header.Get("X-Gateway-Token")
		if r.URL.Path == "/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{
					{"id": "qwen2.5:14b"},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client := NewClient(&config.OpenAIConfig{
		Provider: "openai_compatible",
		BaseURL:  srv.URL,
		APIKey:   "",
		Headers: map[string]string{
			"X-Gateway-Token": "gw-secret",
		},
	}, srv.Client(), nil)

	models, resolved, err := client.ListModelsWithEndpoint(context.Background())
	if err != nil {
		t.Fatalf("ListModelsWithEndpoint failed: %v", err)
	}
	if gotAuth != "" {
		t.Fatalf("expected empty Authorization header for keyless request, got %q", gotAuth)
	}
	if gotCustom != "gw-secret" {
		t.Fatalf("X-Gateway-Token = %q, want gw-secret", gotCustom)
	}
	if resolved != srv.URL+"/v1" {
		t.Fatalf("resolved = %q, want %q", resolved, srv.URL+"/v1")
	}
	if !reflect.DeepEqual(models, []string{"qwen2.5:14b"}) {
		t.Fatalf("models = %v", models)
	}
}

func TestListModelsWithEndpoint_AuthErrorStopsFallback(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid api key"}`))
	}))
	defer srv.Close()

	client := NewClient(&config.OpenAIConfig{
		Provider: "openai_compatible",
		BaseURL:  srv.URL,
		APIKey:   "bad-key",
	}, srv.Client(), nil)

	_, _, err := client.ListModelsWithEndpoint(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 APIError, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected 1 call (no fallback on 401), got %d", calls)
	}
}
