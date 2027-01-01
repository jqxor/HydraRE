package platform

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderHeadersAreValidatedAndNormalized(t *testing.T) {
	s := testStore(t)
	item, err := s.SaveRuntime("providers", RuntimeInput{
		RuntimeItem: RuntimeItem{ID: "headers", Name: "Headers Provider", Enabled: true, BaseURL: "https://provider.example.test/v1", APIFormat: "responses", Model: "fixture", Headers: map[string]string{"x-custom-header": " value ", "X-Trace-Id": "trace"}},
		Token:       "synthetic-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.Headers["X-Custom-Header"] != "value" || item.Headers["X-Trace-Id"] != "trace" || len(item.Headers) != 2 {
		t.Fatalf("headers not normalized: %+v", item.Headers)
	}
	config, err := s.RuntimeConfig()
	if err != nil {
		t.Fatal(err)
	}
	if config["providers"][0].Headers["X-Custom-Header"] != "value" {
		t.Fatalf("headers missing from runtime config: %+v", config["providers"])
	}
	for _, headers := range []map[string]string{
		{"Bad\r\nName": "value"},
		{"X-Test": "bad\nvalue"},
		{"X-Test": "bad\x01value"},
		{"Host": "ok", "Content-Length": "12"},
	} {
		if _, err := s.SaveRuntime("providers", RuntimeInput{RuntimeItem: RuntimeItem{ID: "bad", Name: "Bad", Enabled: true, BaseURL: "https://provider.example.test/v1", APIFormat: "responses", Headers: headers}, Token: "key"}); err == nil {
			t.Fatalf("invalid headers accepted: %+v", headers)
		}
	}
}

func TestProviderTestAndModelRoutesSendCustomHeaders(t *testing.T) {
	var gotTestHeader, gotSavedHeader string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			gotSavedHeader = r.Header.Get("X-Saved-Header")
			if r.Header.Get("Authorization") != "Bearer saved-key" {
				t.Errorf("saved authorization = %q", r.Header.Get("Authorization"))
			}
			json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"id": "fixture-model"}}})
			return
		}
		gotTestHeader = r.Header.Get("X-Test-Header")
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("test authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"OK"}]}],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`))
	}))
	defer origin.Close()
	s := testStore(t)
	if _, err := s.SaveRuntime("providers", RuntimeInput{RuntimeItem: RuntimeItem{ID: "saved", Name: "Saved", Enabled: true, BaseURL: origin.URL + "/v1", APIFormat: "chat_completions", Model: "fixture-model", Headers: map[string]string{"X-Saved-Header": "saved-value"}}, Token: "saved-key"}); err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(s, t.TempDir(), "127.0.0.1:39190")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"base_url": origin.URL + "/v1", "api_format": "responses", "auth_mode": "bearer", "token": "test-key", "model": "fixture-model", "headers": map[string]string{"X-Test-Header": "test-value"}})
	if response := call(h, "POST", "/api/runtime/providers/test", string(body)); response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	if gotTestHeader != "test-value" {
		t.Fatalf("provider test custom header = %q", gotTestHeader)
	}
	body, _ = json.Marshal(map[string]any{"provider_id": "saved", "base_url": origin.URL + "/v1", "api_format": "chat_completions", "auth_mode": "bearer"})
	if response := call(h, "POST", "/api/runtime/providers/models", string(body)); response.Code != 200 || !strings.Contains(response.Body.String(), "fixture-model") {
		t.Fatal(response.Code, response.Body.String())
	}
	if gotSavedHeader != "saved-value" {
		t.Fatalf("saved provider custom header = %q", gotSavedHeader)
	}
}

func TestSavedProviderHeadersAreOnlyInheritedForSameEndpoint(t *testing.T) {
	var sameEndpointHeader, changedEndpointHeader string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/responses":
			sameEndpointHeader = r.Header.Get("X-Saved-Header")
		case "/v2/responses":
			changedEndpointHeader = r.Header.Get("X-Saved-Header")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"OK"}]}]}`))
	}))
	defer origin.Close()
	s := testStore(t)
	if _, err := s.SaveRuntime("providers", RuntimeInput{RuntimeItem: RuntimeItem{ID: "saved", Name: "Saved", Enabled: true, BaseURL: origin.URL + "/v1", APIFormat: "responses", Model: "fixture-model", Headers: map[string]string{"X-Saved-Header": "saved-value"}}, Token: "saved-key"}); err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(s, t.TempDir(), "127.0.0.1:39190")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"provider_id": "saved", "base_url": origin.URL + "/v1", "api_format": "responses", "auth_mode": "bearer", "token": "saved-key", "model": "fixture-model"})
	if response := call(h, "POST", "/api/runtime/providers/test", string(body)); response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	if sameEndpointHeader != "saved-value" {
		t.Fatalf("same endpoint header = %q", sameEndpointHeader)
	}
	body, _ = json.Marshal(map[string]any{"provider_id": "saved", "base_url": origin.URL + "/v2", "api_format": "responses", "auth_mode": "bearer", "token": "saved-key", "model": "fixture-model"})
	if response := call(h, "POST", "/api/runtime/providers/test", string(body)); response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	if changedEndpointHeader != "" {
		t.Fatalf("saved header leaked to changed endpoint: %q", changedEndpointHeader)
	}
}
