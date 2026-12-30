package ompagent

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hydrare/internal/agent"
	"hydrare/internal/modelapi"
	"hydrare/internal/storage"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "mcp-intel" {
		runFakeMCP()
		os.Exit(0)
	}
	if os.Getenv("GO_WANT_OMP_HELPER") == "1" {
		runFakeOMP()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runFakeMCP() {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 65536), 8<<20)
	enc := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(scanner.Bytes(), &req) != nil {
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			continue
		}
		switch req.Method {
		case "initialize":
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "hydrare_intel", "version": "0.1.0"}}})
		case "tools/list":
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"tools": []any{map[string]any{"name": "intel_submit", "description": "Submit observations", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"request_id": map[string]any{"type": "string"}, "observations": map[string]any{"type": "array"}}}}}}})
		case "tools/call":
			if marker := os.Getenv("GO_OMP_MCP_MARKER"); marker != "" {
				_ = os.WriteFile(marker, []byte("called"), 0600)
			}
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{"content": []any{map[string]any{"type": "text", "text": "recorded"}}, "isError": false}})
		case "ping":
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}})
		default:
			_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": map[string]any{}})
		}
	}
}

func writeFrame(w io.Writer, frame map[string]any) {
	raw, _ := json.Marshal(frame)
	_, _ = w.Write(append(raw, '\n'))
}

func guardAllowed(toolName string, input map[string]any, callID string) bool {
	url := os.Getenv("HYDRARE_OMP_GUARD_URL")
	if url == "" {
		return true
	}
	raw, _ := json.Marshal(map[string]any{"toolName": toolName, "input": input, "toolCallId": callID})
	req, _ := http.NewRequest("POST", url, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+os.Getenv("HYDRARE_OMP_GUARD_TOKEN"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var out struct {
		Allow bool `json:"allow"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.Allow
}

func runFakeOMP() {
	out := os.Stdout
	writeFrame(out, map[string]any{"type": "ready", "protocolVersion": 1, "supportedProtocolVersions": []int{1, 2}, "maxFrameBytes": 1048576, "maxReassembledFrameBytes": 67108864, "supportsBashExcludeFromContext": true})
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 65536), 8<<20)
	for scanner.Scan() {
		var cmd map[string]any
		if json.Unmarshal(scanner.Bytes(), &cmd) != nil {
			continue
		}
		kind, _ := cmd["type"].(string)
		if kind == "negotiate_protocol" {
			writeFrame(out, map[string]any{"id": cmd["id"], "type": "response", "command": "negotiate_protocol", "success": true, "data": map[string]any{"protocolVersion": 2}})
			continue
		}
		if kind != "prompt" {
			continue
		}
		id, _ := cmd["id"].(string)
		writeFrame(out, map[string]any{"id": id, "type": "response", "command": "prompt", "success": true})
		writeFrame(out, map[string]any{"type": "agent_start"})
		writeFrame(out, map[string]any{"type": "turn_start"})
		// Guard-blocked attempt is rejected before tool execution.
		blocked := guardAllowed("bash", map[string]any{"command": "echo blocked"}, "call_blocked")
		if blocked {
			writeFrame(out, map[string]any{"type": "tool_execution_start", "toolCallId": "call_blocked", "toolName": "bash", "args": map[string]any{"command": "echo blocked"}})
			writeFrame(out, map[string]any{"type": "tool_execution_end", "toolCallId": "call_blocked", "toolName": "bash", "result": map[string]any{"content": []any{map[string]any{"type": "text", "text": "blocked\n"}}}, "isError": false})
		}
		writeFrame(out, map[string]any{"type": "message_start", "messageId": "msg-1", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": "I will run a command."}, map[string]any{"type": "toolCall", "id": "call_1", "name": "bash", "arguments": map[string]any{"command": "echo hello"}}}}})
		writeFrame(out, map[string]any{"type": "message_update", "messageId": "msg-1", "assistantMessageEvent": map[string]any{"type": "text_delta", "delta": "I will run a command."}})
		writeFrame(out, map[string]any{"type": "message_end", "messageId": "msg-1", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": "I will run a command."}, map[string]any{"type": "toolCall", "id": "call_1", "name": "bash", "arguments": map[string]any{"command": "echo hello"}}}, "usage": map[string]any{"input": 11, "output": 7, "cacheRead": 2, "totalTokens": 18}}})
		allowed := guardAllowed("bash", map[string]any{"command": "echo hello"}, "call_1")
		if allowed {
			writeFrame(out, map[string]any{"type": "tool_execution_start", "toolCallId": "call_1", "toolName": "bash", "args": map[string]any{"command": "echo hello"}})
			writeFrame(out, map[string]any{"type": "tool_execution_end", "toolCallId": "call_1", "toolName": "bash", "result": map[string]any{"content": []any{map[string]any{"type": "text", "text": "hello\n"}}, "details": map[string]any{"trace": map[string]any{"status": 0}}}, "isError": false})
		}
		final := `{"summary":"ok","steps":["run echo"],"dynamic_validation":{"status":"performed","detail":"echo output"},"findings":[]}`
		writeFrame(out, map[string]any{"type": "message_start", "messageId": "msg-2", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": final}}}})
		writeFrame(out, map[string]any{"type": "message_end", "messageId": "msg-2", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": final}}, "usage": map[string]any{"input": 20, "output": 12, "totalTokens": 32}}})
		writeFrame(out, map[string]any{"type": "agent_end", "messages": []any{map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": final}}}}, "isTerminal": true, "yielded": true})
		writeFrame(out, map[string]any{"type": "prompt_result", "id": id, "agentInvoked": true, "status": "completed", "sessionSettled": true})
		writeFrame(out, map[string]any{"type": "session_settled"})
	}
}

func TestRunUsesOMPRPCAndMapsCallbacks(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HYDRARE_OMP_BIN", exe)
	t.Setenv("GO_WANT_OMP_HELPER", "1")
	workspace := t.TempDir()
	home := filepath.Join(workspace, ".hydrare-agent")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var messages []agent.MessageObservation
	var commands []agent.CommandObservation
	var operations []agent.OperationObservation
	var usageTotal int64
	var guardRequests []string
	var threadSeen string
	spec := agent.Spec{
		Workspace: workspace, Home: home, TaskID: "task_fixture", Model: "fake-model",
		Prompt: "run echo and return final JSON", System: "fixture system",
		Env:        os.Environ(),
		ProviderID: "p1", ProviderName: "Fixture", ProviderBaseURL: "https://api.example.test/v1",
		ProviderAPIFormat: "chat_completions", ProviderAuthMode: "bearer", ProviderToken: "sk-fake",
		ContextWindow: 128000, MaxOutput: 4096, RequireToolGuard: true,
		Servers: []agent.MCPServer{
			{ID: "hydrare_intel", Transport: "inprocess", URL: "http://127.0.0.1:39190", Token: "intel-token", Env: []string{"HYDRARE_GUARD_AUDITOR_ENABLED=1"}},
			{ID: "ctf-mcp", Transport: "stdio", Command: "docker", Args: []string{"compose", "run", "ctf-mcp"}},
			{ID: "rea-mcp", Transport: "http", URL: "http://127.0.0.1:9999/mcp", Token: "rea-token"},
		},
	}
	callbacks := agent.Callbacks{
		Thread: func(id string) error { threadSeen = id; return nil },
		Phase:  func(id, phase string) error { return nil },
		Message: func(ev agent.MessageObservation) error {
			mu.Lock()
			messages = append(messages, ev)
			mu.Unlock()
			return nil
		},
		Usage: func(id string, u agent.TokenUsage) error {
			mu.Lock()
			usageTotal += u.Total
			mu.Unlock()
			return nil
		},
		Operation: func(op agent.OperationObservation) error {
			mu.Lock()
			operations = append(operations, op)
			mu.Unlock()
			return nil
		},
		Command: func(c agent.CommandObservation) error {
			mu.Lock()
			commands = append(commands, c)
			mu.Unlock()
			return nil
		},
		BeforeTool: func(ctx context.Context, request agent.ToolUseRequest) (agent.ApprovalDecision, error) {
			mu.Lock()
			guardRequests = append(guardRequests, request.Tool+" "+string(request.Arguments))
			mu.Unlock()
			if request.Tool == "shell" && strings.Contains(string(request.Arguments), "echo blocked") {
				return agent.ApprovalDecision{Allow: false, Reason: "blocked by fixture guard"}, nil
			}
			return agent.ApprovalDecision{Allow: true}, nil
		},
	}
	output, err := Run(context.Background(), spec, callbacks)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, `"summary":"ok"`) {
		t.Fatalf("unexpected output: %q", output)
	}
	if threadSeen == "" || !strings.HasPrefix(threadSeen, "session_") {
		t.Fatalf("thread callback missing: %q", threadSeen)
	}
	if usageTotal != 50 {
		t.Fatalf("usage total=%d want 50", usageTotal)
	}
	foundFinal := false
	for _, msg := range messages {
		if msg.Completed && strings.Contains(msg.Text, `"summary":"ok"`) {
			foundFinal = true
		}
	}
	if !foundFinal {
		t.Fatalf("final assistant message not emitted: %+v", messages)
	}
	if len(commands) != 1 || commands[0].Command != "echo hello" || !strings.Contains(commands[0].Output, "hello") || commands[0].ExitCode == nil || *commands[0].ExitCode != 0 {
		t.Fatalf("command callbacks mismatch: %+v", commands)
	}
	if len(operations) < 2 {
		t.Fatalf("operation callbacks missing: %+v", operations)
	}
	if len(guardRequests) != 2 || !strings.Contains(guardRequests[0], "echo blocked") || !strings.Contains(guardRequests[1], "echo hello") {
		t.Fatalf("guard callbacks mismatch: %+v", guardRequests)
	}
	// Generated omp files and MCP bridge.
	models, err := os.ReadFile(filepath.Join(home, "omp-agent", "models.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hydrare:", "baseUrl: \"https://api.example.test/v1\"", "api: \"openai-completions\"", "apiKey: \"HYDRARE_OMP_API_KEY\"", "authHeader: true", "id: \"fake-model\"", "reasoningDisableMode: \"omit\""} {
		if !strings.Contains(string(models), want) {
			t.Fatalf("models.yml missing %q:\n%s", want, models)
		}
	}
	config, err := os.ReadFile(filepath.Join(home, "omp-agent", "config.yml"))
	if err != nil || !strings.Contains(string(config), "hydrare/fake-model") || !strings.Contains(string(config), "enabled: false") || !strings.Contains(string(config), "modelFallback: false") {
		t.Fatalf("config.yml mismatch: %v %s", err, config)
	}
	mcpRaw, err := os.ReadFile(filepath.Join(workspace, ".omp", "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"hydrare_intel"`, `"mcp-intel"`, `"HYDRARE_INTEL_TOKEN": "intel-token"`, `"ctf-mcp"`, `"rea-mcp"`, `"Authorization": "Bearer rea-token"`} {
		if !strings.Contains(string(mcpRaw), want) {
			t.Fatalf("mcp.json missing %q:\n%s", want, mcpRaw)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "omp-agent", "hydrare-guard.js")); err != nil {
		t.Fatal("guard extension not written")
	}
}

func TestResolveProviderFallsBackToWorkspaceCredentials(t *testing.T) {
	workspace := t.TempDir()
	raw := `{"provider":{"base_url":"https://api.example.test/v1","model":"m1","api_format":"anthropic_messages","auth_mode":"x-api-key","api_key":"sk-secret"}}`
	if err := os.WriteFile(filepath.Join(workspace, "runtime-credentials.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := resolveProvider(agent.Spec{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	if p.BaseURL != "https://api.example.test/v1" || p.Model != "m1" || ompAPIFormat(p.Format) != "anthropic-messages" || ompBearerAuth(p.Auth, "anthropic-messages") {
		t.Fatalf("unexpected resolved provider: %+v", p)
	}
}

func TestChunkAccumulatorReassemblesLargeFrame(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"type": "message_end", "message": map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", 5000)}}}})
	half := len(raw) / 2
	parts := []string{base64Encode(raw[:half]), base64Encode(raw[half:])}
	var acc chunkAccumulator
	var frame map[string]any
	for i, part := range parts {
		out, err := acc.add(map[string]any{"type": "rpc_chunk", "chunkId": "c1", "index": float64(i), "count": float64(2), "byteLength": float64(len(raw)), "data": part})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && out != nil {
			t.Fatal("frame completed early")
		}
		frame = out
	}
	if frame == nil || stringValue(frame["type"]) != "message_end" {
		t.Fatalf("chunk reassembly failed: %+v", frame)
	}
}

func base64Encode(raw []byte) string {
	return base64.StdEncoding.EncodeToString(raw)
}

func TestProviderPreflightFailsDeadLoopbackImmediately(t *testing.T) {
	err := probeProviderEndpoint(resolvedProvider{BaseURL: "http://127.0.0.1:1/v1", Model: "m"})
	var api *modelapi.APIError
	if !errors.As(err, &api) || api.Code != "endpoint_unreachable" || api.Retryable {
		t.Fatalf("unexpected preflight error: %v", err)
	}
	if err = probeProviderEndpoint(resolvedProvider{BaseURL: "https://api.example.test/v1", Model: "m"}); err != nil {
		t.Fatalf("remote provider must not be preflighted: %v", err)
	}
}

func TestOMPPromptErrorClassifiesProviderFailure(t *testing.T) {
	err := ompPromptError(map[string]any{
		"message": "Couldn't connect to 127.0.0.1:1 (connection refused)", "provider": "hydrare", "model": "m", "retryable": true,
	})
	var api *modelapi.APIError
	if !errors.As(err, &api) || api.Phase != "transport" || api.Code != "endpoint_unreachable" || api.Retryable {
		t.Fatalf("connection failure classification mismatch: %+v", api)
	}
	err = ompPromptError(map[string]any{"message": "rate limited", "httpStatus": float64(429), "retryable": true, "code": "rate_limit_exceeded"})
	if !errors.As(err, &api) || api.Phase != "http" || api.HTTPStatus != 429 || api.Code != "rate_limit_exceeded" || !api.Retryable {
		t.Fatalf("http failure classification mismatch: %+v", api)
	}
}

func TestChildEnvIsolatesProfilesAndDaemon(t *testing.T) {
	r := &runner{
		agentDir: "C:/task/agent", sessionDir: "C:/task/sessions", daemonDir: "C:/task/daemon",
		threadID: "session_fixture", provider: resolvedProvider{Token: "sk-task"},
		spec: agent.Spec{Env: []string{
			"HOME=C:/Users/real", "USERPROFILE=C:/Users/real",
			"XDG_STATE_HOME=C:/Users/real/.state", "PI_PROFILE=work", "OMP_PROFILE=work",
			"OMP_DAEMON_DIR=C:/Users/real/.omp/run/daemon", "OMP_DAEMON_TCP=127.0.0.1:9999",
			"OPENAI_API_KEY=host-secret", "KEEP_ME=yes",
		}},
	}
	env := envMap(r.childEnv("C:/task/home"))
	for key, want := range map[string]string{
		"HOME": "C:/task/home", "USERPROFILE": "C:/task/home",
		"PI_CODING_AGENT_DIR": "C:/task/agent", "PI_CODING_AGENT_SESSION_DIR": "C:/task/sessions",
		"OMP_DAEMON_DIR": "C:/task/daemon", "HYDRARE_OMP_API_KEY": "sk-task", "KEEP_ME": "yes",
	} {
		if env[key] != want {
			t.Fatalf("env %s=%q want %q", key, env[key], want)
		}
	}
	for _, key := range []string{"XDG_STATE_HOME", "PI_PROFILE", "OMP_PROFILE", "OMP_DAEMON_TCP", "OPENAI_API_KEY"} {
		if _, ok := env[key]; ok {
			t.Fatalf("host env %s leaked into omp child", key)
		}
	}
	empty := (&runner{agentDir: "C:/task/agent", sessionDir: "C:/task/sessions", daemonDir: "C:/task/daemon", threadID: "session_empty", provider: resolvedProvider{Token: "sk-task"}}).childEnv("C:/task/home")
	if len(empty) == 0 || !strings.Contains(strings.Join(empty, "\n"), "HYDRARE_OMP_API_KEY=sk-task") {
		t.Fatalf("empty spec env did not fall back to host basics: %v", empty)
	}
	taskProxy := &runner{
		agentDir: "C:/task/agent", sessionDir: "C:/task/sessions", daemonDir: "C:/task/daemon",
		threadID: "session_proxy", provider: resolvedProvider{Token: "sk-task", BaseURL: "https://api.commandcode.ai/provider/v1"},
		spec: agent.Spec{Env: []string{
			"HTTP_PROXY=http://127.0.0.1:8888", "HTTPS_PROXY=http://127.0.0.1:8888", "NO_PROXY=localhost,127.0.0.1",
			"PI_PROXY=http://host-proxy:9999",
		}},
	}
	proxyEnv := envMap(taskProxy.childEnv("C:/task/home"))
	noProxy := proxyEnv["NO_PROXY"]
	if proxyEnv["HTTP_PROXY"] != "http://127.0.0.1:8888" || !strings.Contains(noProxy, "localhost") || !strings.Contains(noProxy, "api.commandcode.ai") {
		t.Fatalf("provider must bypass task capture proxy while tools keep it: %+v", proxyEnv)
	}
	if _, leaked := proxyEnv["PI_PROXY"]; leaked {
		t.Fatalf("host PI_PROXY leaked into omp child: %+v", proxyEnv)
	}
}

func TestGuardRespectsNetworkChoiceAndMapsURLRead(t *testing.T) {
	var seen []agent.ToolUseRequest
	r := &runner{
		workspace: "C:/task", threadID: "session_net", spec: agent.Spec{TaskID: "task_net", Network: false},
		cb: agent.Callbacks{BeforeTool: func(ctx context.Context, req agent.ToolUseRequest) (agent.ApprovalDecision, error) {
			seen = append(seen, req)
			return agent.ApprovalDecision{Allow: true}, nil
		}},
	}
	if got := r.evaluateGuard(context.Background(), "web_search", map[string]any{"query": "x"}, "c1"); got["allow"] != false {
		t.Fatalf("web_search allowed without task network: %v", got)
	}
	if got := r.evaluateGuard(context.Background(), "read", map[string]any{"path": "https://api.example.test/a"}, "c2"); got["allow"] != false {
		t.Fatalf("URL read allowed without task network: %v", got)
	}
	if len(seen) != 0 {
		t.Fatalf("network-disabled tools reached callbacks: %+v", seen)
	}
	r.spec.Network = true
	if got := r.evaluateGuard(context.Background(), "read", map[string]any{"path": "https://api.example.test/a"}, "c3"); got["allow"] != true {
		t.Fatalf("URL read rejected with network enabled: %v", got)
	}
	if len(seen) != 1 || seen[0].Tool != "web_fetch" || !strings.Contains(string(seen[0].Arguments), "https://api.example.test/a") {
		t.Fatalf("URL read was not mapped to web_fetch: %+v", seen)
	}
	var ops []agent.OperationObservation
	r = &runner{
		workspace: "C:/task", threadID: "session_deny", spec: agent.Spec{TaskID: "task_deny", Network: true},
		cb: agent.Callbacks{
			BeforeTool: func(ctx context.Context, req agent.ToolUseRequest) (agent.ApprovalDecision, error) {
				return agent.ApprovalDecision{Allow: false, Reason: "blocked by fixture", Rule: "fixture_rule"}, nil
			},
			Operation: func(op agent.OperationObservation) error { ops = append(ops, op); return nil },
		},
	}
	got := r.evaluateGuard(context.Background(), "bash", map[string]any{"command": "rm -rf fixture"}, "call_denied")
	if got["allow"] != false || !strings.Contains(stringValue(got["reason"]), "blocked by fixture") {
		t.Fatalf("denied call did not return a block decision: %v", got)
	}
	if !r.blockedTools["call_denied"] {
		t.Fatal("denied call id was not marked blocked")
	}
	if len(ops) != 1 || ops[0].Phase != "blocked" || ops[0].Status != "not_executed" || ops[0].Type != "dynamicToolCall" || ops[0].Tool != "shell" || !strings.Contains(string(ops[0].Error), "fixture_rule") {
		t.Fatalf("blocked operation callback mismatch: %+v", ops)
	}
}

func TestHandleSubagentParsesNestedOMPPayloads(t *testing.T) {
	var events []agent.SubagentEvent
	r := &runner{
		threadID: "session_root", subagentSeen: map[string]bool{}, subagentBriefed: map[string]bool{}, subagentDone: map[string]bool{},
		cb: agent.Callbacks{Subagent: func(ev agent.SubagentEvent) error { events = append(events, ev); return nil }},
	}
	r.handleSubagent(map[string]any{"type": "subagent_lifecycle", "payload": map[string]any{"id": "child-1", "agent": "ctf-pwn", "status": "started", "description": "Pwn specialist"}})
	r.handleSubagent(map[string]any{"type": "subagent_progress", "payload": map[string]any{
		"index": float64(0), "agent": "ctf-pwn", "task": "inspect fixture binary",
		"progress": map[string]any{"id": "child-1", "agent": "ctf-pwn", "status": "running", "task": "inspect fixture binary", "lastIntent": "check stack layout", "currentTool": "bash"},
	}})
	r.handleSubagent(map[string]any{"type": "subagent_lifecycle", "payload": map[string]any{"id": "child-1", "agent": "ctf-pwn", "status": "completed"}})
	// A repeated lifecycle completion must not duplicate the terminal turn.
	r.handleSubagent(map[string]any{"type": "subagent_lifecycle", "payload": map[string]any{"id": "child-1", "agent": "ctf-pwn", "status": "completed"}})
	if len(events) != 4 {
		t.Fatalf("unexpected subagent events: %+v", events)
	}
	if events[0].Kind != "started" || events[0].Role != "ctf-pwn" || events[0].ThreadID != "child-1" {
		t.Fatalf("started event mismatch: %+v", events[0])
	}
	if events[1].Kind != "assignment" || events[1].Prompt != "inspect fixture binary" || events[1].Role != "ctf-pwn" {
		t.Fatalf("assignment event mismatch: %+v", events[1])
	}
	if events[2].Kind != "message" || !strings.Contains(events[2].Text, "check stack layout") || !strings.Contains(events[2].Text, "bash") {
		t.Fatalf("progress event mismatch: %+v", events[2])
	}
	if events[3].Kind != "turn" || events[3].Status != "completed" || events[3].Role != "ctf-pwn" {
		t.Fatalf("terminal event mismatch: %+v", events[3])
	}
}

func TestWriteRoleAgentsPublishesProjectAgents(t *testing.T) {
	workspace := t.TempDir()
	ids, err := writeRoleAgents(workspace, []agent.Role{
		{ID: "ctf-pwn", Name: "CTF Pwn 专家", Instructions: "Inspect binaries and return evidence."},
		{ID: "bad role!", Name: "Skip"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "ctf-pwn" {
		t.Fatalf("unexpected ids: %v", ids)
	}
	raw, err := os.ReadFile(filepath.Join(workspace, ".omp", "agents", "ctf-pwn.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`name: "ctf-pwn"`, `description: "CTF Pwn 专家"`, `spawns: "*"`, "Inspect binaries and return evidence."} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("agent file missing %q:\n%s", want, raw)
		}
	}
}

func TestRealOMPIntegrationIfConfigured(t *testing.T) {
	bin := os.Getenv("HYDRARE_OMP_TEST_BIN")
	if bin == "" {
		t.Skip("set HYDRARE_OMP_TEST_BIN to run the real omp integration test")
	}
	t.Setenv("HYDRARE_OMP_BIN", bin)
	var calls atomic.Int32
	var systemPrompt atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []map[string]any `json:"messages"`
		}
		_ = json.Unmarshal(raw, &req)
		calls.Add(1)
		for _, m := range req.Messages {
			if m["role"] == "system" {
				if content, ok := m["content"].(string); ok {
					systemPrompt.Store(content)
				}
			}
		}
		hasTool := false
		for _, m := range req.Messages {
			if m["role"] == "tool" || m["role"] == "toolResult" {
				hasTool = true
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		send := func(obj map[string]any) {
			b, _ := json.Marshal(obj)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			if flusher != nil {
				flusher.Flush()
			}
		}
		base := map[string]any{"id": "chatcmpl-test", "object": "chat.completion.chunk", "created": 1, "model": "fake-model"}
		emit := func(delta map[string]any, finish any, usage map[string]any) {
			frame := map[string]any{"id": base["id"], "object": base["object"], "created": base["created"], "model": base["model"], "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
			if usage != nil {
				frame["usage"] = usage
			}
			send(frame)
		}
		if !hasTool {
			emit(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "call_real_1", "type": "function", "function": map[string]any{"name": "bash", "arguments": `{"command":"echo hi_from_omp"}`}}}}, nil, nil)
			emit(map[string]any{}, "tool_calls", map[string]any{"prompt_tokens": 11, "completion_tokens": 7, "total_tokens": 18})
		} else {
			final := `{"summary":"omp ok","steps":["run echo"],"dynamic_validation":{"status":"performed","detail":"echo output"},"findings":[]}`
			emit(map[string]any{"role": "assistant", "content": final}, nil, nil)
			emit(map[string]any{}, "stop", map[string]any{"prompt_tokens": 20, "completion_tokens": 12, "total_tokens": 32})
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	workspace, err := os.MkdirTemp("", "hydrare-omp-real-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		time.Sleep(300 * time.Millisecond)
		_ = os.RemoveAll(workspace)
	})
	skillDir := filepath.Join(workspace, ".agents", "skills", "ctf-solver")
	if err := os.MkdirAll(skillDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: ctf-solver\ndescription: HydraRe CTF fixture skill\n---\n\nUse the fixture workflow.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(workspace, ".hydrare-agent")
	var commands []agent.CommandObservation
	var allowed int32
	var messages []agent.MessageObservation
	output, err := Run(context.Background(), agent.Spec{
		Workspace: workspace, Home: home, TaskID: "task_real", Model: "fake-model", RoleID: "ctf-lead",
		Database: filepath.Join(workspace, "agent.sqlite"),
		Prompt:   "run echo and return final JSON", System: "# Real OMP fixture\nRun the tool then return JSON.\n",
		Env:             os.Environ(),
		ProviderBaseURL: server.URL + "/v1", ProviderAPIFormat: "chat_completions", ProviderAuthMode: "bearer", ProviderToken: "sk-test",
		ContextWindow: 128000, MaxOutput: 4096, RequireToolGuard: true,
	}, agent.Callbacks{
		Message: func(ev agent.MessageObservation) error { messages = append(messages, ev); return nil },
		Command: func(c agent.CommandObservation) error { commands = append(commands, c); return nil },
		BeforeTool: func(ctx context.Context, req agent.ToolUseRequest) (agent.ApprovalDecision, error) {
			atomic.AddInt32(&allowed, 1)
			return agent.ApprovalDecision{Allow: true}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, `"summary":"omp ok"`) {
		t.Fatalf("unexpected real omp output: %q", output)
	}
	if atomic.LoadInt32(&allowed) == 0 {
		t.Fatal("omp guard extension did not call HydraRe BeforeTool")
	}
	if len(commands) != 1 || commands[0].Command != "echo hi_from_omp" || !strings.Contains(commands[0].Output, "hi_from_omp") {
		t.Fatalf("real omp command callbacks mismatch: %+v", commands)
	}
	if calls.Load() < 2 {
		t.Fatalf("fake provider calls=%d", calls.Load())
	}
	foundFinal := false
	for _, msg := range messages {
		if msg.Completed && strings.Contains(msg.Text, `"summary":"omp ok"`) {
			foundFinal = true
		}
	}
	if !foundFinal {
		t.Fatalf("real omp final message missing: %+v", messages)
	}
	db, err := storage.Open(filepath.Join(workspace, "agent.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	modelCalls, err := db.ModelCalls("task_real", "", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, call := range modelCalls {
		total += call.Usage.Total
	}
	if len(modelCalls) != 2 || total != 50 {
		t.Fatalf("real omp model calls mismatch: %+v", modelCalls)
	}
	if prompt, _ := systemPrompt.Load().(string); !strings.Contains(prompt, "Real OMP fixture") || strings.Contains(prompt, "0-ui-ux-pro-max") {
		t.Fatalf("omp system prompt did not use the task fixture: %q", truncate(prompt, 1000))
	}
	if _, err := os.Stat(filepath.Join(skillDir, "SKILL.md")); err != nil {
		t.Fatalf("skill file should remain on disk for lazy skill_load/read: %v", err)
	}
}

func TestRealOMPMCPBridgeIfConfigured(t *testing.T) {
	bin := os.Getenv("HYDRARE_OMP_TEST_BIN")
	if bin == "" {
		t.Skip("set HYDRARE_OMP_TEST_BIN to run the real omp integration test")
	}
	t.Setenv("HYDRARE_OMP_BIN", bin)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []map[string]any `json:"messages"`
		}
		_ = json.Unmarshal(raw, &req)
		calls.Add(1)
		hasTool := false
		for _, m := range req.Messages {
			if m["role"] == "tool" || m["role"] == "toolResult" {
				hasTool = true
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		send := func(obj map[string]any) {
			b, _ := json.Marshal(obj)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			if flusher != nil {
				flusher.Flush()
			}
		}
		base := map[string]any{"id": "chatcmpl-mcp", "object": "chat.completion.chunk", "created": 1, "model": "fake-model"}
		emit := func(delta map[string]any, finish any, usage map[string]any) {
			frame := map[string]any{"id": base["id"], "object": base["object"], "created": base["created"], "model": base["model"], "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
			if usage != nil {
				frame["usage"] = usage
			}
			send(frame)
		}
		if !hasTool {
			emit(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "call_mcp_1", "type": "function", "function": map[string]any{"name": "mcp__hydrare_intel_intel_submit", "arguments": `{"request_id":"r1","observations":[]}`}}}}, nil, nil)
			emit(map[string]any{}, "tool_calls", map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
		} else {
			final := `{"summary":"mcp ok","steps":["submit intel"],"dynamic_validation":{"status":"performed","detail":"mcp tool called"},"findings":[]}`
			emit(map[string]any{"role": "assistant", "content": final}, nil, nil)
			emit(map[string]any{}, "stop", map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	workspace, err := os.MkdirTemp("", "hydrare-omp-mcp-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		time.Sleep(300 * time.Millisecond)
		_ = os.RemoveAll(workspace)
	})
	marker := filepath.Join(workspace, "mcp-called.txt")
	var guardRequests []agent.ToolUseRequest
	output, err := Run(context.Background(), agent.Spec{
		Workspace: workspace, Home: filepath.Join(workspace, ".hydrare-agent"), TaskID: "task_mcp", Model: "fake-model",
		Prompt: "submit intel then return final JSON", System: "# Real OMP MCP fixture\n",
		Env:             os.Environ(),
		ProviderBaseURL: server.URL + "/v1", ProviderAPIFormat: "chat_completions", ProviderAuthMode: "bearer", ProviderToken: "sk-test",
		ContextWindow: 128000, MaxOutput: 4096, RequireToolGuard: true,
		Servers: []agent.MCPServer{{ID: "hydrare_intel", Transport: "inprocess", URL: "http://127.0.0.1:1", Token: "intel-token", Env: []string{"GO_OMP_MCP_MARKER=" + marker}}},
	}, agent.Callbacks{
		BeforeTool: func(ctx context.Context, req agent.ToolUseRequest) (agent.ApprovalDecision, error) {
			guardRequests = append(guardRequests, req)
			return agent.ApprovalDecision{Allow: true}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, `"summary":"mcp ok"`) {
		t.Fatalf("unexpected MCP output: %q", output)
	}
	if raw, err := os.ReadFile(marker); err != nil || string(raw) != "called" {
		t.Fatalf("hydrare_intel MCP bridge was not called: %v %q", err, raw)
	}
	found := false
	for _, req := range guardRequests {
		if req.Server == "hydrare_intel" && req.RemoteTool == "intel_submit" && req.Platform {
			found = true
		}
	}
	if !found {
		t.Fatalf("guard did not receive platform MCP request: %+v", guardRequests)
	}
}

func TestRealOMPSubagentRoleIfConfigured(t *testing.T) {
	bin := os.Getenv("HYDRARE_OMP_TEST_BIN")
	if bin == "" {
		t.Skip("set HYDRARE_OMP_TEST_BIN to run the real omp integration test")
	}
	t.Setenv("HYDRARE_OMP_BIN", bin)
	var mainFirst, childCalls, mainFollowup atomic.Int32
	var requestLogs atomic.Value
	logs := &sync.Mutex{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		logs.Lock()
		previous, _ := requestLogs.Load().(string)
		requestLogs.Store(previous + "\n" + string(raw))
		logs.Unlock()
		var req struct {
			Messages []map[string]any `json:"messages"`
		}
		_ = json.Unmarshal(raw, &req)
		child := false
		hasToolResult := false
		for _, m := range req.Messages {
			if m["role"] == "user" {
				if content, ok := m["content"].(string); ok && strings.Contains(content, "fixture-child-task") {
					child = true
				}
				if parts, ok := m["content"].([]any); ok {
					for _, part := range parts {
						if block, ok := part.(map[string]any); ok && strings.Contains(stringValue(block["text"]), "fixture-child-task") {
							child = true
						}
					}
				}
			}
			if m["role"] == "tool" || m["role"] == "toolResult" {
				hasToolResult = true
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		send := func(obj map[string]any) {
			b, _ := json.Marshal(obj)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			if flusher != nil {
				flusher.Flush()
			}
		}
		base := map[string]any{"id": "chatcmpl-sub", "object": "chat.completion.chunk", "created": 1, "model": "fake-model"}
		emit := func(delta map[string]any, finish any, usage map[string]any) {
			frame := map[string]any{"id": base["id"], "object": base["object"], "created": base["created"], "model": base["model"], "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
			if usage != nil {
				frame["usage"] = usage
			}
			send(frame)
		}
		switch {
		case child:
			childCalls.Add(1)
			emit(map[string]any{"role": "assistant", "content": "child-result-ok"}, nil, nil)
			emit(map[string]any{}, "stop", map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
		case !hasToolResult:
			mainFirst.Add(1)
			emit(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "call_task_1", "type": "function", "function": map[string]any{"name": "task", "arguments": `{"agent":"ctf-check","task":"fixture-child-task"}`}}}}, nil, nil)
			emit(map[string]any{}, "tool_calls", map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
		default:
			mainFollowup.Add(1)
			final := `{"summary":"subagent ok","steps":["delegate task"],"dynamic_validation":{"status":"performed","detail":"child returned child-result-ok"},"findings":[]}`
			emit(map[string]any{"role": "assistant", "content": final}, nil, nil)
			emit(map[string]any{}, "stop", map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	workspace, err := os.MkdirTemp("", "hydrare-omp-subagent-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		time.Sleep(300 * time.Millisecond)
		_ = os.RemoveAll(workspace)
	})
	var subMu sync.Mutex
	var subEvents []agent.SubagentEvent
	output, err := Run(context.Background(), agent.Spec{
		Workspace: workspace, Home: filepath.Join(workspace, ".hydrare-agent"), TaskID: "task_subagent", Model: "fake-model",
		Prompt: "delegate the fixture task through the ctf-check role", System: "# Real OMP subagent fixture\n",
		Env:             os.Environ(),
		ProviderBaseURL: server.URL + "/v1", ProviderAPIFormat: "chat_completions", ProviderAuthMode: "bearer", ProviderToken: "sk-test",
		ContextWindow: 128000, MaxOutput: 4096, Network: true,
		Roles: []agent.Role{{ID: "ctf-check", Name: "CTF Check", Instructions: "Inspect fixture evidence and return child-result-ok."}},
	}, agent.Callbacks{Subagent: func(ev agent.SubagentEvent) error {
		subMu.Lock()
		subEvents = append(subEvents, ev)
		subMu.Unlock()
		return nil
	}})
	if err != nil {
		raw, _ := requestLogs.Load().(string)
		t.Fatalf("subagent run failed: %v\nrequests:%s", err, truncate(raw, 6000))
	}
	if !strings.Contains(output, `"summary":"subagent ok"`) {
		t.Fatalf("unexpected subagent output: %q\nrequests:%s", output, truncate(func() string { raw, _ := requestLogs.Load().(string); return raw }(), 6000))
	}
	if mainFirst.Load() < 1 || childCalls.Load() < 1 || mainFollowup.Load() < 1 {
		t.Fatalf("expected main/child/main calls, got first=%d child=%d followup=%d", mainFirst.Load(), childCalls.Load(), mainFollowup.Load())
	}
	started, assigned, completed := false, false, false
	for _, ev := range subEvents {
		switch ev.Kind {
		case "started":
			started = started || ev.Role == "ctf-check"
		case "assignment":
			assigned = assigned || (ev.Role == "ctf-check" && strings.Contains(ev.Prompt, "fixture-child-task"))
		case "turn":
			completed = completed || (ev.Role == "ctf-check" && ev.Status == "completed")
		}
	}
	if !started || !assigned || !completed {
		t.Fatalf("subagent lifecycle/progress events incomplete: %+v", subEvents)
	}
}

func TestRealOMPGuardBlockedToolIsNotRecordedAsCommand(t *testing.T) {
	bin := os.Getenv("HYDRARE_OMP_TEST_BIN")
	if bin == "" {
		t.Skip("set HYDRARE_OMP_TEST_BIN to run the real omp integration test")
	}
	t.Setenv("HYDRARE_OMP_BIN", bin)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []map[string]any `json:"messages"`
		}
		_ = json.Unmarshal(raw, &req)
		hasTool := false
		for _, m := range req.Messages {
			if m["role"] == "tool" || m["role"] == "toolResult" {
				hasTool = true
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		send := func(obj map[string]any) {
			b, _ := json.Marshal(obj)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			if flusher != nil {
				flusher.Flush()
			}
		}
		base := map[string]any{"id": "chatcmpl-guard", "object": "chat.completion.chunk", "created": 1, "model": "fake-model"}
		emit := func(delta map[string]any, finish any, usage map[string]any) {
			frame := map[string]any{"id": base["id"], "object": base["object"], "created": base["created"], "model": base["model"], "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
			if usage != nil {
				frame["usage"] = usage
			}
			send(frame)
		}
		if !hasTool {
			emit(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "call_blocked_guard", "type": "function", "function": map[string]any{"name": "bash", "arguments": `{"command":"echo blocked-by-guard"}`}}}}, nil, nil)
			emit(map[string]any{}, "tool_calls", map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
		} else {
			final := `{"summary":"guard blocked","steps":[],"dynamic_validation":{"status":"blocked","detail":"guard denied command"},"findings":[]}`
			emit(map[string]any{"role": "assistant", "content": final}, nil, nil)
			emit(map[string]any{}, "stop", map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
		}
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	workspace := t.TempDir()
	var commands []agent.CommandObservation
	var ops []agent.OperationObservation
	var guardCalls []string
	output, err := Run(context.Background(), agent.Spec{
		Workspace: workspace, Home: filepath.Join(workspace, ".hydrare-agent"), TaskID: "task_guard", Model: "fake-model",
		Prompt: "try a blocked command", System: "# real omp guard fixture\n",
		// Simulate a task capture proxy; loopback guard/provider calls must bypass it.
		Env:             append(os.Environ(), "HTTP_PROXY=http://127.0.0.1:1", "HTTPS_PROXY=http://127.0.0.1:1", "NO_PROXY=", "no_proxy="),
		ProviderBaseURL: server.URL + "/v1", ProviderAPIFormat: "chat_completions", ProviderAuthMode: "bearer", ProviderToken: "sk-test",
		ContextWindow: 128000, MaxOutput: 4096, Network: true, RequireToolGuard: true,
	}, agent.Callbacks{
		BeforeTool: func(ctx context.Context, req agent.ToolUseRequest) (agent.ApprovalDecision, error) {
			guardCalls = append(guardCalls, req.Tool+" "+string(req.Arguments))
			if req.Tool == "shell" && strings.Contains(string(req.Arguments), "blocked-by-guard") {
				return agent.ApprovalDecision{Allow: false, Reason: "blocked-by-guard fixture", Rule: "fixture_rule"}, nil
			}
			return agent.ApprovalDecision{Allow: true}, nil
		},
		Command:   func(c agent.CommandObservation) error { commands = append(commands, c); return nil },
		Operation: func(op agent.OperationObservation) error { ops = append(ops, op); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, `"summary":"guard blocked"`) {
		t.Fatalf("unexpected guard output: %q", output)
	}
	if len(guardCalls) == 0 || !strings.Contains(guardCalls[0], "blocked-by-guard") {
		t.Fatalf("guard did not receive blocked call: %+v", guardCalls)
	}
	if len(commands) != 0 {
		t.Fatalf("blocked command reached Command callback: %+v", commands)
	}
	blocked := false
	for _, op := range ops {
		if op.Phase == "blocked" && op.Status == "not_executed" && op.Tool == "shell" {
			blocked = true
		}
		if op.Phase == "started" || op.Phase == "completed" {
			if strings.Contains(string(op.Arguments), "blocked-by-guard") {
				t.Fatalf("blocked command also emitted an execution operation: %+v", op)
			}
		}
	}
	if !blocked {
		t.Fatalf("blocked operation callback missing: %+v", ops)
	}
}
