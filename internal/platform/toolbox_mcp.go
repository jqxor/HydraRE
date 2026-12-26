package platform

import (
	"database/sql"
	"os/exec"
)

// toolboxMCPItems are built-in MCP entries for the bundled Docker toolbox.
// They are seeded only in desktop/Docker mode so the MCP tab and the capability
// counter reflect the servers that ship with the repository.
func toolboxMCPItems(root string) []RuntimeItem {
	command := "docker"
	prefix := []string{"compose"}
	compose := dockerToolboxCompose(root)
	if compose == "" {
		compose = "docker/toolbox/compose.yml"
	}
	if bin, parts, path, err := dockerComposeInvocation(root); err == nil {
		command, prefix, compose = bin, parts, path
	}
	entry := func(id, name, script string) RuntimeItem {
		args := append(append([]string{}, prefix...), "-f", compose, "run", "--rm", "-T", "toolbox", script)
		return RuntimeItem{ID: id, Name: name, Enabled: true, Transport: "stdio", Command: command, Args: args, Builtin: true, BuiltinVersion: 1, UpdatedAt: now()}
	}
	return []RuntimeItem{
		entry("pentest-mcp", "Pentest MCP", "pentest-mcp"),
		entry("rust-asc", "rust_ASC MCP", "rust_ASC mcp"),
		entry("jadx-mcp", "JADX Headless MCP", "jadx-mcp --transport stdio"),
		entry("rea-mcp", "REA MCP", "rea mcp"),
		entry("ctf-mcp", "CTF MCP", "ctf-mcp"),
	}
}

func ensureToolboxMCP(s *Store) error {
	items := toolboxMCPItems(s.Root)
	return s.transaction(func(tx *sql.Tx) error {
		for _, item := range items {
			key := "runtime_mcp:" + item.ID
			if _, err := get[RuntimeItem](tx, "runtime_mcp", key); err == nil {
				continue
			}
			if err := save(tx, "runtime_mcp", key, item); err != nil {
				return err
			}
		}
		return nil
	})
}

func toolboxMCPConfigured(root string) bool {
	return dockerToolboxEnabled() || dockerToolboxCompose(root) != ""
}

func toolboxMCPStatus(s *Store) []DefaultItemState {
	if !toolboxMCPConfigured(s.Root) {
		return nil
	}
	out := []DefaultItemState{}
	for _, item := range toolboxMCPItems(s.Root) {
		state := DefaultItemState{Kind: "mcp", ID: item.ID, Name: item.Name, Installed: true, Enabled: true, Builtin: true, Status: "installed"}
		if _, err := exec.LookPath(item.Command); err != nil {
			state.Status = "missing"
			state.Note = "Docker Compose 不可用"
		}
		out = append(out, state)
	}
	return out
}
