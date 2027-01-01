package guard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestJudgeAndAuditorApplyConfiguredHeaders(t *testing.T) {
	allow := `{"allow":true,"category":"safe","reason":"ok"}`
	audit := `{"violations":[],"notes":[]}`
	tests := []struct {
		name, format, path, response string
		run                          func(JudgeConfig) error
	}{
		{"judge_responses", "responses", "/responses", allow, func(cfg JudgeConfig) error {
			_, err := NewResponsesJudge(cfg).Review(context.Background(), Request{Command: "curl https://api.example.test/profile"})
			return err
		}},
		{"judge_chat", "chat_completions", "/chat/completions", allow, func(cfg JudgeConfig) error {
			_, err := NewResponsesJudge(cfg).Review(context.Background(), Request{Command: "curl https://api.example.test/profile"})
			return err
		}},
		{"audit_responses", "responses", "/responses", audit, func(cfg JudgeConfig) error {
			_, err := AuditReview(context.Background(), cfg, "role", json.RawMessage(`{}`))
			return err
		}},
		{"audit_chat", "chat_completions", "/chat/completions", audit, func(cfg JudgeConfig) error {
			_, err := AuditReview(context.Background(), cfg, "role", json.RawMessage(`{}`))
			return err
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tc.path {
					t.Errorf("path = %q, want %q", r.URL.Path, tc.path)
				}
				if r.Header.Get("X-Custom") != "custom-value" {
					t.Errorf("X-Custom = %q", r.Header.Get("X-Custom"))
				}
				if r.Header.Get("Authorization") != "Bearer override-token" {
					t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
				}
				w.Header().Set("Content-Type", "application/json")
				if tc.format == "chat_completions" {
					_ = json.NewEncoder(w).Encode(map[string]any{
						"choices": []any{map[string]any{"message": map[string]any{"content": tc.response}, "finish_reason": "stop"}},
						"usage":   map[string]any{"prompt_tokens": 1, "completion_tokens": 1},
					})
					return
				}
				_, _ = w.Write([]byte(`{"output_text":` + strconv.Quote(tc.response) + `}`))
			}))
			defer server.Close()
			cfg := JudgeConfig{BaseURL: server.URL, Model: "fixture", Token: "token", APIFormat: tc.format, AuthMode: "bearer", Client: server.Client(), Headers: map[string]string{"x-custom": "custom-value", "Authorization": "Bearer override-token"}}
			if err := tc.run(cfg); err != nil {
				t.Fatal(err)
			}
		})
	}
}
