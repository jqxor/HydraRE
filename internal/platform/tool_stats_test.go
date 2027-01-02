package platform

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hydrare/internal/agent"
)

func TestToolStatsRecordsSkillAndMCPUsage(t *testing.T) {
	s := testStore(t)
	project := testProject(t, s)
	saveSkill(t, s, "alpha-skill")
	if _, err := s.SaveRuntime("mcp", RuntimeInput{RuntimeItem: RuntimeItem{ID: "ext-a", Name: "External A", Enabled: true, Transport: "http", URL: "http://127.0.0.1:9999/mcp"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveRuntime("mcp", RuntimeInput{RuntimeItem: RuntimeItem{ID: "ext-b", Name: "External B", Enabled: false, Transport: "stdio", Command: "fixture-mcp"}}); err != nil {
		t.Fatal(err)
	}
	task := runtimeTask(t, s, project)
	mutateTask(t, s, task.ID, func(task *Task) {
		task.Runtime.Skills = append(task.Runtime.Skills, RuntimeItem{ID: "alpha-skill", Name: "Skill alpha-skill", Enabled: true, Content: "synthetic skill body"})
	})
	task, _ = s.Task(task.ID)
	q := QueueEntry{ID: "tool-stats-queue", TaskID: task.ID, ProjectID: task.ProjectID, Module: "backend", Status: "running"}
	if err := s.transaction(func(tx *sql.Tx) error { return save(tx, moduleQueueKind, q.ID, q) }); err != nil {
		t.Fatal(err)
	}

	fakeMCP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		var result any = map[string]any{}
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "fake-tool-stats", "version": "1"}}
		case "tools/call":
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "ok"}}, "isError": false}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer fakeMCP.Close()

	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()
	mux := http.NewServeMux()
	rt.RegisterIntelRoutes(mux, "127.0.0.1:39190")
	audited := s.auditHTTP(mux)
	token, session := rt.issueIntelSession(task.ProjectID, task.ID, q.ID, "tool-stats-run", newSecretSet())
	defer rt.revokeIntelSession(session)
	session.taskName, session.module = task.Name, "backend"
	session.setMCPServers(t.TempDir(), []agent.MCPServer{{ID: "ext-a", Name: "External A", Transport: "http", URL: fakeMCP.URL}})

	if response := intelRequest(t, audited, "127.0.0.1:5555", token, "/api/internal/work/skill_load", map[string]any{"id": "alpha-skill", "reason": "统计验证"}); response.Code != 200 {
		t.Fatalf("skill_load failed: %d %s", response.Code, response.Body)
	}
	if response := intelRequest(t, audited, "127.0.0.1:5555", token, "/api/internal/intel/list", map[string]any{}); response.Code != 200 {
		t.Fatalf("intel_list failed: %d %s", response.Code, response.Body)
	}
	if response := intelRequest(t, audited, "127.0.0.1:5555", token, "/api/internal/mcp/call", map[string]any{"server": "ext-a", "tool": "do_thing", "arguments": map[string]any{}}); response.Code != 200 {
		t.Fatalf("mcp_call failed: %d %s", response.Code, response.Body)
	}

	handler := testHandler(t, s)
	stats := decodeToolStats(t, handler)
	if stats.SkillTotalUses != 1 || stats.SkillUsed != 1 || stats.SkillConfigured != 1 {
		t.Fatalf("skill totals mismatch: %+v", stats)
	}
	if len(stats.Skills) != 1 || stats.Skills[0].ID != "alpha-skill" || stats.Skills[0].Uses != 1 || !stats.Skills[0].Configured {
		t.Fatalf("skill detail mismatch: %+v", stats.Skills)
	}
	if stats.ExternalMCPTotalUses != 1 || stats.HostMCPTotalUses != 2 || stats.MCPTotalUses != 3 {
		t.Fatalf("mcp totals mismatch: %+v", stats)
	}
	if stats.MCPConfigured != 2 || stats.MCPUsed != 1 {
		t.Fatalf("mcp catalog counts mismatch: %+v", stats)
	}
	servers := map[string]toolStatMCPServer{}
	for _, server := range stats.MCPServers {
		servers[server.ID] = server
	}
	if external := servers["ext-a"]; external.Uses != 1 || len(external.Tools) != 1 || external.Tools[0].Tool != "do_thing" || external.Tools[0].Uses != 1 {
		t.Fatalf("external server stats mismatch: %+v", external)
	}
	if disabled := servers["ext-b"]; disabled.Configured != true || disabled.Enabled != false || disabled.Uses != 0 {
		t.Fatalf("disabled server catalog missing: %+v", disabled)
	}
	host := servers[reservedIntelMCPID]
	if !host.Host || host.Uses != 2 || len(host.Tools) != 2 {
		t.Fatalf("host MCP stats mismatch: %+v", host)
	}
	hostTools := map[string]int64{}
	for _, tool := range host.Tools {
		hostTools[tool.Tool] = tool.Uses
	}
	if hostTools["skill_load"] != 1 || hostTools["intel_list"] != 1 || hostTools["mcp_call"] != 0 {
		t.Fatalf("host tool breakdown mismatch: %+v", hostTools)
	}
	if len(stats.Recent) != 4 {
		t.Fatalf("recent usage count mismatch: %+v", stats.Recent)
	}

	// The audit log retains the optional MCP tool name header for future stats
	// while the fallback path mapping still labels historical entries.
	if _, err := s.db.Exec(`UPDATE operation_audit SET body=json_set(body,'$.details.mcp_tool','intel_list') WHERE body LIKE '%/api/internal/intel/list%'`); err != nil {
		t.Fatal(err)
	}
}

func TestToolStatsBackfillsHistoricalRecordsIdempotently(t *testing.T) {
	s := testStore(t)
	project := testProject(t, s)
	saveSkill(t, s, "alpha-skill")
	task := runtimeTask(t, s, project)
	mutateTask(t, s, task.ID, func(task *Task) {
		task.CapabilityUses = append(task.CapabilityUses, CapabilityUse{ID: "hist-skill-use", Kind: "skill", CapabilityID: "alpha-skill", Name: "Skill alpha-skill", Module: "backend", RunID: "run-hist", Status: "loaded", Source: "skill_load", CreatedAt: "2027-01-01T10:00:00+08:00", UpdatedAt: "2027-01-01T10:00:00+08:00"})
	})
	entries := []OperationAudit{
		{ID: "audit_hist_host", Time: "2027-01-01T10:01:00+08:00", Actor: "ai", Source: "http", Action: "POST /api/internal/intel/list", Summary: "调用任务工具", Status: "success", ProjectID: project.ID, TaskID: task.ID, TaskName: task.Name, Module: "backend", Method: "POST", Path: "/api/internal/intel/list", Details: map[string]any{"mcp_tool": "intel_list"}},
		{ID: "audit_hist_external", Time: "2027-01-01T10:02:00+08:00", Actor: "ai", Source: "http", Action: "POST /api/internal/mcp/call", Summary: "调用任务工具", Status: "failure", ProjectID: project.ID, TaskID: task.ID, TaskName: task.Name, Module: "backend", Method: "POST", Path: "/api/internal/mcp/call", Details: map[string]any{"request": map[string]any{"server": "rea-mcp", "tool": "get_page"}}},
		{ID: "audit_hist_native", Time: "2027-01-01T10:03:00+08:00", Actor: "ai", Source: "native", Action: "mcpToolCall", Summary: "调用 MCP 工具", Status: "success", ProjectID: project.ID, TaskID: task.ID, TaskName: task.Name, Module: "backend", Details: map[string]any{"server": "rea-mcp", "tool": "rea-mcp__get_page"}},
		{ID: "audit_hist_read", Time: "2027-01-01T10:04:00+08:00", Actor: "ai", Source: "native", Action: "dynamicToolCall", Summary: "调用动态工具", Status: "success", ProjectID: project.ID, TaskID: task.ID, TaskName: task.Name, Module: "backend", Details: map[string]any{"tool": "read", "arguments": map[string]any{"path": ".agents/skills/alpha-skill/SKILL.md"}}},
		{ID: "audit_hist_command", Time: "2027-01-01T10:05:00+08:00", Actor: "ai", Source: "native", Action: "command", Summary: "执行命令", Status: "success", ProjectID: project.ID, TaskID: task.ID, TaskName: task.Name, Module: "backend", Details: map[string]any{"command": "cat .agents/skills/alpha-skill/SKILL.md | head -40"}},
	}
	for _, entry := range entries {
		if err := s.recordOperation(entry); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec("DELETE FROM tool_usage; DELETE FROM tool_usage_migrations"); err != nil {
		t.Fatal(err)
	}
	if err := s.initToolUsage(); err != nil {
		t.Fatal(err)
	}
	handler := testHandler(t, s)
	first := decodeToolStats(t, handler)
	if first.SkillTotalUses != 3 {
		t.Fatalf("backfilled skill uses mismatch: %+v", first.Skills)
	}
	if first.HostMCPTotalUses != 1 || first.ExternalMCPTotalUses != 2 || first.MCPTotalUses != 3 {
		t.Fatalf("backfilled mcp totals mismatch: %+v", first)
	}
	servers := map[string]toolStatMCPServer{}
	for _, server := range first.MCPServers {
		servers[server.ID] = server
	}
	if host := servers[reservedIntelMCPID]; host.Uses != 1 || len(host.Tools) != 1 || host.Tools[0].Tool != "intel_list" {
		t.Fatalf("backfilled host stats mismatch: %+v", host)
	}
	if rea := servers["rea-mcp"]; rea.Uses != 2 || len(rea.Tools) != 1 || rea.Tools[0].Tool != "get_page" || rea.Tools[0].Uses != 2 || rea.Tools[0].Success != 1 {
		t.Fatalf("backfilled external stats mismatch: %+v", rea)
	}

	// Re-running the migration must not double-count existing rows.
	if _, err := s.db.Exec("DELETE FROM tool_usage_migrations"); err != nil {
		t.Fatal(err)
	}
	if err := s.initToolUsage(); err != nil {
		t.Fatal(err)
	}
	second := decodeToolStats(t, handler)
	if second.SkillTotalUses != first.SkillTotalUses || second.MCPTotalUses != first.MCPTotalUses || len(second.Recent) != len(first.Recent) {
		t.Fatalf("tool stats backfill is not idempotent: before=%+v after=%+v", first, second)
	}
}

func decodeToolStats(t *testing.T, handler http.Handler) toolStatsResponse {
	t.Helper()
	response := call(handler, "GET", "/api/tool-stats", "")
	if response.Code != 200 {
		t.Fatalf("tool stats endpoint failed: %d %s", response.Code, response.Body)
	}
	var stats toolStatsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &stats); err != nil {
		t.Fatalf("tool stats response invalid: %v %s", err, response.Body)
	}
	return stats
}

func TestToolStatsPathMappingAndSkillPath(t *testing.T) {
	cases := map[string]string{
		"/api/internal/work/validation_begin": "validation_begin",
		"/api/internal/device-ui/observe":     "device_ui_observe",
		"/api/internal/probe/start":           "probe_server_start",
		"/api/internal/reverse/status":        "reverse_tool_status",
		"/api/internal/android/deeplinks":     "android_deeplinks",
		"/api/internal/context/read":          "task_context_read",
		"/api/internal/report/analysis":       "report_analysis_put",
		"/api/internal/intel/list":            "intel_list",
		"/api/internal/mcp/tools":             "mcp_tools",
	}
	for path, want := range cases {
		if got := mcpToolNameForPath(path); got != want {
			t.Fatalf("path %s => %q, want %q", path, got, want)
		}
	}
	for path, want := range map[string]string{
		".agents/skills/alpha-skill/SKILL.md":                  "alpha-skill",
		"E:\\work\\.agents\\skills\\jsb-chain-probe\\SKILL.md": "jsb-chain-probe",
		".agents/skills/runtime-environment/SKILL.md":          "",
		"../.agents/skills/not-a-skill/other.md":               "",
		".agents/skills/alpha-skill/reference/guide.md":        "",
		"task-context.json":                                    "",
	} {
		if got := skillIDFromPath(path); got != want {
			t.Fatalf("skill path %q => %q, want %q", path, got, want)
		}
	}
	if got := skillIDsFromCommand("cd .hydrare-tmp && cat .agents/skills/alpha-skill/SKILL.md | tail -c 2000"); len(got) != 1 || got[0] != "alpha-skill" {
		t.Fatalf("command skill read detection mismatch: %v", got)
	}
	if got := skillIDsFromCommand("ls .agents/skills/alpha-skill/"); len(got) != 0 {
		t.Fatalf("directory listing must not count as skill use: %v", got)
	}
	if got := skillIDsFromCommand("cat .agents/skills/runtime-environment/SKILL.md"); len(got) != 0 {
		t.Fatalf("auto-injected environment skill must not count as a catalog skill: %v", got)
	}
	if !strings.Contains(mcpToolNameForPath("/api/internal/work/skill_load"), "skill_load") {
		t.Fatal("skill_load path mapping missing")
	}
}
