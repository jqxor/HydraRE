package platform

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"hydrare/internal/agent"
)

func TestLazyMCPGatewayListsColdServersAndStartsOnlyOnToolsOrCall(t *testing.T) {
	var initialized, listed, called atomic.Int32
	var lastArgs string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if req.ID == nil {
			w.WriteHeader(202)
			return
		}
		var result any
		switch req.Method {
		case "initialize":
			initialized.Add(1)
			result = map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "fake-lazy", "version": "1"}}
		case "tools/list":
			listed.Add(1)
			result = map[string]any{"tools": []any{
				map[string]any{"name": "echo_text", "description": "Echo text back", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}}},
				map[string]any{"name": "other_tool", "description": "Unrelated", "inputSchema": map[string]any{"type": "object"}},
			}}
		case "tools/call":
			called.Add(1)
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &params)
			raw, _ := json.Marshal(params.Arguments)
			lastArgs = string(raw)
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "echo:" + params.Name + ":" + lastArgs}}, "isError": false}
		default:
			result = map[string]any{}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer server.Close()

	store := testStore(t)
	rt := NewRuntimeIntegration(store)
	defer rt.Close()
	mux := http.NewServeMux()
	rt.RegisterIntelRoutes(mux, "127.0.0.1:12345")
	token, session := rt.issueIntelSession("project_fixture", "task_fixture", "queue_fixture", "run_fixture", newSecretSet())
	defer rt.revokeIntelSession(session)
	workspace := t.TempDir()
	session.setMCPServers(workspace, []agent.MCPServer{{ID: "lazy-rea", Name: "REA MCP", Transport: "http", URL: server.URL}})

	response := intelRequest(t, mux, "127.0.0.1:5555", token, "/api/internal/mcp/list", map[string]any{})
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"lazy-rea"`) || !strings.Contains(response.Body.String(), `"status":"cold"`) {
		t.Fatalf("lazy list failed: %d %s", response.Code, response.Body)
	}
	if initialized.Load() != 0 || listed.Load() != 0 || called.Load() != 0 {
		t.Fatalf("list should not start external server: init=%d list=%d call=%d", initialized.Load(), listed.Load(), called.Load())
	}

	response = intelRequest(t, mux, "127.0.0.1:5555", token, "/api/internal/mcp/tools", map[string]any{"server": "lazy-rea", "query": "echo"})
	if response.Code != 200 || !strings.Contains(response.Body.String(), "echo_text") || strings.Contains(response.Body.String(), "other_tool") {
		t.Fatalf("filtered tools failed: %d %s", response.Code, response.Body)
	}
	if initialized.Load() != 1 || listed.Load() != 1 {
		t.Fatalf("first tools request did not lazily start server: init=%d list=%d", initialized.Load(), listed.Load())
	}
	response = intelRequest(t, mux, "127.0.0.1:5555", token, "/api/internal/mcp/tools", map[string]any{"server": "lazy-rea", "tool": "echo_text"})
	if response.Code != 200 || !strings.Contains(response.Body.String(), "inputSchema") || initialized.Load() != 1 {
		t.Fatalf("exact tool schema should reuse connection: %d %s init=%d", response.Code, response.Body, initialized.Load())
	}

	response = intelRequest(t, mux, "127.0.0.1:5555", token, "/api/internal/mcp/call", map[string]any{"server": "lazy-rea", "tool": "echo_text", "arguments": map[string]any{"text": "hello"}})
	if response.Code != 200 || !strings.Contains(response.Body.String(), "echo:echo_text") || lastArgs != `{"text":"hello"}` || called.Load() != 1 {
		t.Fatalf("lazy call failed: %d %s args=%s called=%d", response.Code, response.Body, lastArgs, called.Load())
	}

	// Unknown servers and missing arguments fail cleanly without starting anything.
	response = intelRequest(t, mux, "127.0.0.1:5555", token, "/api/internal/mcp/tools", map[string]any{"server": "missing"})
	if response.Code != 502 || initialized.Load() != 1 {
		t.Fatalf("unknown server should fail: %d %s init=%d", response.Code, response.Body, initialized.Load())
	}
	response = intelRequest(t, mux, "127.0.0.1:5555", token, "/api/internal/mcp/call", map[string]any{"server": "lazy-rea", "tool": "echo_text", "arguments": "not-an-object"})
	if response.Code != 502 || called.Load() != 1 {
		t.Fatalf("invalid arguments should fail before call: %d %s called=%d", response.Code, response.Body, called.Load())
	}
}
