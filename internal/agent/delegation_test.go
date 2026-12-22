package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"hydrare/internal/agent/contract"
)

func TestParseSpawnAcceptsTaskAndLegacyPrompt(t *testing.T) {
	for _, raw := range []string{
		`{"role":"worker","task":"current task"}`,
		`{"role":"worker","prompt":"legacy task"}`,
	} {
		opts, task, err := parseSpawn(json.RawMessage(raw))
		if err != nil || opts.role != "worker" || task == "" {
			t.Fatalf("parseSpawn(%s) = %+v %q %v", raw, opts, task, err)
		}
	}
	if _, _, err := parseSpawn(json.RawMessage(`{"role":"worker"}`)); err == nil {
		t.Fatal("spawn without a task was accepted")
	}
	if _, _, err := parseSpawn(json.RawMessage(`{"task":"x","schema":"not-object"}`)); err == nil {
		t.Fatal("non-object schema was accepted")
	}
}

func TestResolveAdhocRoleUsesInstructionsAndBoundedIdentifier(t *testing.T) {
	e := &engine{spec: Spec{Roles: []Role{{ID: "worker", Name: "Worker", Instructions: "role rules"}}}}
	role, err := e.resolveRole("", childOptions{Instructions: "check login flow", Tools: []string{"shell"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(role.ID, "adhoc-") || !identifier.MatchString(role.ID) {
		t.Fatalf("ad-hoc id is not a safe identifier: %q", role.ID)
	}
	if !strings.Contains(role.Instructions, "check login flow") || len(role.Tools) != 1 {
		t.Fatalf("ad-hoc role lost instructions or tools: %+v", role)
	}
	if _, err := e.resolveRole("unknown", childOptions{}); err == nil {
		t.Fatal("unknown role without instructions was accepted")
	}
}

func TestApplyToolAllowlistKeepsReplyChannel(t *testing.T) {
	e := &engine{
		spec: Spec{ToolAllowlist: []string{"shell"}},
		tools: map[string]runtimeTool{
			"shell":          {definition: contract.Tool{Name: "shell"}},
			"workspace_read": {definition: contract.Tool{Name: "workspace_read"}},
			"reply":          {definition: contract.Tool{Name: "reply"}},
		},
	}
	e.applyToolAllowlist()
	if _, ok := e.tools["workspace_read"]; ok {
		t.Fatal("allowlist did not remove workspace_read")
	}
	if _, ok := e.tools["shell"]; !ok {
		t.Fatal("allowlist removed an allowed tool")
	}
	if _, ok := e.tools["reply"]; !ok {
		t.Fatal("allowlist removed the structured-result channel")
	}
}
