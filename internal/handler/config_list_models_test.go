package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"cyberstrike-ai/internal/config"
)

func TestListModels_ForwardsHeadersAndResolvesV1Fallback(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var gotSession, gotCustom, gotAuth string
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		gotSession = r.Header.Get("X-Opencode-Session")
		gotCustom = r.Header.Get("X-Custom-Token")
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	h := &ConfigHandler{config: &config.Config{}, logger: zap.NewNop()}
	body := `{"provider":"openai_compatible","base_url":"` + srv.URL + `","api_key":"","headers":{"X-Opencode-Session":"%session_id%","X-Custom-Token":"abc"}}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/config/list-models", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	h.ListModels(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["success"] != true {
		t.Fatalf("expected success=true, got %s", w.Body.String())
	}
	if resp["resolved_base_url"] != srv.URL+"/v1" {
		t.Fatalf("resolved_base_url = %v, want %s", resp["resolved_base_url"], srv.URL+"/v1")
	}
	if gotSession != "list-models" {
		t.Fatalf("X-Opencode-Session = %q, want list-models", gotSession)
	}
	if gotCustom != "abc" {
		t.Fatalf("X-Custom-Token = %q, want abc", gotCustom)
	}
	if gotAuth != "" {
		t.Fatalf("expected empty Authorization for keyless request, got %q", gotAuth)
	}
}

func TestListModels_SupportsClaude(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var gotKey, gotVer string
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-api-key")
		gotVer = r.Header.Get("anthropic-version")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"claude-sonnet-4-20250514"}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	h := &ConfigHandler{config: &config.Config{}, logger: zap.NewNop()}
	body := `{"provider":"claude","base_url":"` + srv.URL + `","api_key":"sk-ant-123"}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/config/list-models", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")

	h.ListModels(c)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["success"] != true {
		t.Fatalf("expected success=true, got %s", w.Body.String())
	}
	if gotKey != "sk-ant-123" || gotVer != "2023-06-01" {
		t.Fatalf("claude headers mismatch: key=%q ver=%q", gotKey, gotVer)
	}
}

func TestListModels_RejectsEmptyURLAndKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &ConfigHandler{config: &config.Config{}, logger: zap.NewNop()}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/config/list-models", strings.NewReader(`{"provider":"openai_compatible","base_url":"","api_key":""}`))
	c.Request.Header.Set("Content-Type", "application/json")

	h.ListModels(c)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", w.Code, w.Body.String())
	}
}
