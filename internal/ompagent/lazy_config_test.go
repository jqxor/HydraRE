package ompagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hydrare/internal/agent"
)

func TestLazyMCPConfigKeepsOnlyInProcessHostServer(t *testing.T) {
	workspace := t.TempDir()
	servers := []agent.MCPServer{
		{ID: "hydrare_intel", Transport: "inprocess", URL: "http://127.0.0.1:39190", Token: "intel-token"},
		{ID: "rea-mcp", Transport: "stdio", Command: "docker", Args: []string{"compose", "run", "rea"}},
		{ID: "pentest-mcp", Transport: "http", URL: "http://127.0.0.1:9999/mcp"},
	}
	if err := writeMCPConfig(workspace, servers, "hydrare.exe", true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(workspace, ".omp", "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.MCPServers) != 1 || parsed.MCPServers["hydrare_intel"] == nil {
		t.Fatalf("lazy mcp.json should only contain hydrare_intel: %s", raw)
	}
	if strings.Contains(string(raw), "rea-mcp") || strings.Contains(string(raw), "pentest-mcp") {
		t.Fatalf("lazy mcp.json started external servers eagerly: %s", raw)
	}
}

func TestSystemAppendDoesNotDuplicateAGENTSContextFile(t *testing.T) {
	workspace := t.TempDir()
	agentDir := filepath.Join(workspace, ".hydrare-agent", "omp-agent")
	system := "# HydraRe instructions\nunique context marker"
	if err := os.WriteFile(filepath.Join(workspace, "AGENTS.md"), []byte(system+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	path, err := writeSystemAppend(agentDir, workspace, system, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "unique context marker") {
		t.Fatalf("system-append duplicated AGENTS.md content: %s", raw)
	}
	if !strings.Contains(string(raw), "OMP 执行内核") || !strings.Contains(string(raw), "运行环境") || !strings.Contains(string(raw), "mcp-hydrare_intel mcp_list") {
		t.Fatalf("kernel note missing lazy skill/MCP guidance: %s", raw)
	}
	// NoTools sessions disable context files, so the full system prompt must
	// be carried by the append file in that mode.
	forced, err := writeSystemAppend(agentDir, workspace, system, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(forced)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "unique context marker") {
		t.Fatalf("forced append omitted system prompt: %s", raw)
	}
}
