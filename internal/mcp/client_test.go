package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStdioMCPCrashHelper(t *testing.T) {
	if os.Getenv("HYDRARE_TEST_MCP_CRASH_HELPER") != "1" {
		return
	}
	fmt.Fprintln(os.Stderr, "Fatal MCP startup error: missing API_TOKEN")
	os.Exit(2)
}

func TestStdioLifecycleAndCancellation(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	c := Attach(a, a, func() { a.Close(); b.Close() })
	defer c.Close()
	go func() {
		scan := bufio.NewScanner(b)
		encoder := json.NewEncoder(b)
		for scan.Scan() {
			var v map[string]any
			json.Unmarshal(scan.Bytes(), &v)
			if v["method"] == "initialize" {
				encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": v["id"], "result": map[string]any{"capabilities": map[string]any{}}})
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := c.Init(ctx); err != nil {
		t.Fatal(err)
	}
	callctx, stop := context.WithCancel(ctx)
	go func() { time.Sleep(10 * time.Millisecond); stop() }()
	if _, err := c.Call(callctx, "tools/call", map[string]any{}); err == nil {
		t.Fatal("cancelled MCP succeeded")
	}
}

type mcpRoundTripFunc func(*http.Request) (*http.Response, error)

func (f mcpRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHTTPSSEReconstructsMultilineEventsAndIgnoresKeepalives(t *testing.T) {
	c := HTTP("http://mcp.example.test/sse", "secret")
	c.http = &http.Client{Transport: mcpRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		sse := strings.Join([]string{
			": keepalive comment",
			"event: ping",
			"data: not-json-ping",
			"",
			"event: message",
			`data: {"jsonrpc":"2.0","id":1,`,
			`data: "result":{"tools":[{"name":"demo"}]}}`,
			"",
			"data: [DONE]",
			"",
		}, "\n")
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
			Body:       io.NopCloser(strings.NewReader(sse)),
			Request:    r,
		}, nil
	})}
	raw, err := c.Call(context.Background(), "tools/list", map[string]any{})
	if err != nil || !strings.Contains(string(raw), `"demo"`) {
		t.Fatalf("expected multiline SSE response, got raw=%s err=%v", raw, err)
	}
}

func TestStdioConcurrentCallsMultiplexByRequestID(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	c := Attach(a, a, func() { a.Close(); b.Close() })
	defer c.Close()
	requests := make(chan map[string]any, 2)
	done := make(chan struct{})
	go func() {
		defer close(done)
		scan := bufio.NewScanner(b)
		encoder := json.NewEncoder(b)
		var pending []map[string]any
		for scan.Scan() {
			var v map[string]any
			if json.Unmarshal(scan.Bytes(), &v) != nil {
				continue
			}
			if v["method"] == "initialize" {
				encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": v["id"], "result": map[string]any{}})
				continue
			}
			if v["id"] == nil {
				continue
			}
			pending = append(pending, v)
			if len(pending) == 2 {
				// Respond in reverse order to prove replies are matched by id.
				for i := len(pending) - 1; i >= 0; i-- {
					req := pending[i]
					encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": req["id"], "result": map[string]any{"method": req["method"]}})
				}
				pending = nil
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.Init(ctx); err != nil {
		t.Fatal(err)
	}
	type result struct {
		raw json.RawMessage
		err error
	}
	results := make(chan result, 2)
	for _, method := range []string{"first", "second"} {
		method := method
		go func() {
			raw, err := c.Call(ctx, method, map[string]any{})
			results <- result{raw, err}
		}()
	}
	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case res := <-results:
			if res.err != nil {
				t.Fatal(res.err)
			}
			var body struct{ Method string }
			if err := json.Unmarshal(res.raw, &body); err != nil || (body.Method != "first" && body.Method != "second") {
				t.Fatalf("unexpected response: %s %v", res.raw, err)
			}
			seen[body.Method] = true
		case <-ctx.Done():
			t.Fatal("concurrent MCP calls were serialized or timed out")
		}
	}
	if !seen["first"] || !seen["second"] {
		t.Fatalf("missing responses: %+v", seen)
	}
	close(requests)
	_ = done
}

func TestStdioStartupCrashIncludesStderrDiagnostic(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	env := append(os.Environ(), "HYDRARE_TEST_MCP_CRASH_HELPER=1")
	c, err := Stdio(ctx, os.Args[0], []string{"-test.run=^TestStdioMCPCrashHelper$"}, env, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	err = c.Init(ctx)
	if err == nil || !strings.Contains(err.Error(), "missing API_TOKEN") {
		t.Fatalf("expected stderr diagnostic in MCP failure, got %v", err)
	}
}
