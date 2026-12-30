package platform

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrepareAutoLoadsRuntimeEnvironmentSkillAndKeepsMCPLazyPool(t *testing.T) {
	store := testStore(t)
	project := testProject(t, store)
	task := runtimeTask(t, store, project)
	rt := NewRuntimeIntegration(store)
	defer rt.Close()
	tc := Toolchain{Tools: []ToolStatus{{ID: "python", Name: "python", Available: true, Path: "python"}}}
	rt.toolchain = tc
	rt.versions = []versionCheck{{Name: "python", Result: "3.13.9", Source: "host"}}
	rt.versionsKey = toolchainVersionKey(tc)
	rt.versionsAt = time.Now()
	rt.intelURL = "http://127.0.0.1:39190"
	session := &intelSession{context: context.Background(), projectID: project.ID, taskID: task.ID, queueID: task.ID + "_backend", runID: "run_fixture", secrets: newSecretSet()}
	spec, _, err := rt.prepare(task, "backend", "task-token", session)
	if err != nil {
		t.Fatal(err)
	}
	if !spec.LazyMCP {
		t.Fatal("main task with an intel session should use lazy MCP")
	}
	for _, want := range []string{"运行环境（启动时自动加载）", "python：3.13.9", "不要再用 `pwd`", "mcp-hydrare_intel mcp_list", "skills", "按需加载"} {
		if !strings.Contains(spec.System, want) {
			t.Fatalf("runtime environment skill missing %q in system prompt", want)
		}
	}
	workspace, err := store.taskDirectory(task)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(workspace, ".agents", "skills", runtimeEnvironmentSkillID, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "name: 运行环境") || !strings.Contains(string(raw), "python：3.13.9") {
		t.Fatalf("runtime environment SKILL.md mismatch: %s", raw)
	}
	if !strings.Contains(spec.System, "运行环境（启动时自动加载）") {
		t.Fatal("runtime environment skill was not injected at startup")
	}
	// Cached tool versions are reused instead of spawning probes again.
	rows := rt.cachedEnvironmentVersions(tc)
	if len(rows) != 1 || rows[0].Result != "3.13.9" {
		t.Fatalf("cached versions mismatch: %+v", rows)
	}
}
