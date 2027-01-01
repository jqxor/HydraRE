package modelapi

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestConfiguredHeadersApplyToListsAndStreams(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{}
	client := New(Config{
		BaseURL: "https://api.example.test/v1", Model: "fixture", Token: "token", Format: Responses,
		Headers: map[string]string{"X-Custom": "custom-value", "Authorization": "Bearer override-token", "Host": "virtual.example.test"},
		Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			mu.Lock()
			seen[r.Method+" "+r.URL.Path] = r.Host + "|" + r.Header.Get("X-Custom") + "|" + r.Header.Get("Authorization")
			mu.Unlock()
			if r.Method == http.MethodGet {
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"fixture"}]}`)), Request: r}, nil
			}
			sse := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"ok\"}\n\n" +
				"data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"ok\"}]}],\"usage\":{\"input_tokens\":5,\"output_tokens\":2,\"total_tokens\":7}}}\n\n"
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(sse)), Request: r}, nil
		})},
	})
	if _, _, err := client.Models(context.Background()); err != nil {
		t.Fatal(err)
	}
	result, err := client.Stream(context.Background(), map[string]any{"input": []any{map[string]any{"role": "user", "content": "hi"}}}, nil)
	if err != nil || Text(result) != "ok" {
		t.Fatalf("stream failed: %v %+v", err, result)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, key := range []string{"GET /v1/models", "POST /v1/responses"} {
		if got := seen[key]; got != "virtual.example.test|custom-value|Bearer override-token" {
			t.Fatalf("%s headers = %q", key, got)
		}
	}
}
