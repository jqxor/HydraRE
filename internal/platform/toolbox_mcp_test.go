package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToolboxMCPCountedWhenComposeAvailable(t *testing.T) {
	t.Setenv("HYDRARE_DOCKER_TOOLBOX", "")
	s := testStore(t)
	dir := filepath.Join(s.Root, "docker", "toolbox")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "compose.yml"), []byte("services: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if !toolboxMCPConfigured(s.Root) {
		t.Fatal("compose file should make toolbox MCP configured without desktop env")
	}
	items := toolboxMCPItems(s.Root)
	if len(items) != 5 {
		t.Fatalf("expected 5 toolbox MCP items, got %d", len(items))
	}
	if err := ensureToolboxMCP(s); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.RuntimeConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg["mcp"]) != 5 {
		t.Fatalf("toolbox MCP items were not seeded into runtime config: %d", len(cfg["mcp"]))
	}
	status, err := RuntimeDefaultsStatus(s, Toolchain{})
	if err != nil {
		t.Fatal(err)
	}
	mcpCount := 0
	hasCTF := false
	for _, item := range status.Items {
		if item.Kind == "mcp" {
			mcpCount++
			if item.ID == "ctf-mcp" {
				hasCTF = true
			}
		}
	}
	if mcpCount != 5 || !hasCTF {
		t.Fatalf("runtime defaults status missing Docker toolbox MCP entries: count=%d ctf=%v", mcpCount, hasCTF)
	}
}
