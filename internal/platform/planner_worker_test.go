package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlannerWorkerPlanAndPoliciesMaterialize(t *testing.T) {
	s := testStore(t)
	project := executionProject(t, s, testProject(t, s))
	saveProvider(t, s)
	if _, err := EnsureRuntimeDefaults(s, Toolchain{}, false); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(project.ID, "Planner worker", "reverse", "sample:missing", "goal", TaskOptions{Mode: "native", Runtime: ExecutionSelection{ProviderID: "test"}})
	if err != nil {
		// Reverse tasks require an existing sample; create a synthetic one.
		sample := managedSample(t, s)
		task, err = s.CreateTaskWithOptions(project.ID, "Planner worker", "reverse", "sample:"+sample.ID, "goal", TaskOptions{Mode: "native", Runtime: ExecutionSelection{ProviderID: "test"}})
		if err != nil {
			t.Fatal(err)
		}
	}
	rt := NewRuntimeIntegration(s)
	defer rt.Close()
	spec, _, err := rt.prepare(task, "reverse", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(spec.System, "Planner / Worker 并行分析框架") || !strings.Contains(spec.System, "agent_spawn_batch") {
		t.Fatal("root instructions missing planner/worker policy")
	}
	if !strings.Contains(spec.System, "不要为了省 token 或省事而串行单发") {
		t.Fatal("root instructions still discourage parallel dispatch")
	}
	planPath := filepath.Join(spec.Workspace, "handoff", "reverse", "plan.json")
	raw, err := os.ReadFile(planPath)
	if err != nil || !strings.Contains(string(raw), `"intents"`) || !strings.Contains(string(raw), task.ID) {
		t.Fatalf("initial planner plan missing or invalid: %v %s", err, raw)
	}
	contextRaw, err := os.ReadFile(filepath.Join(spec.Workspace, "handoff", "reverse", "context.json"))
	if err != nil || !strings.Contains(string(contextRaw), `"plan_path"`) {
		t.Fatalf("handoff context missing plan path: %v", err)
	}
	if len(spec.Roles) == 0 {
		t.Fatal("expected specialist roles")
	}
	for _, role := range spec.Roles {
		if !strings.Contains(role.Instructions, "Worker 执行约束") {
			t.Fatalf("role %s missing worker policy", role.ID)
		}
	}
}

func TestRuntimeLimitsShellConcurrencyDefaultsAndValidation(t *testing.T) {
	s := testStore(t)
	limits, err := s.RuntimeLimits()
	if err != nil {
		t.Fatal(err)
	}
	if limits.ShellConcurrency != 4 || limits.SubagentConcurrency != 6 || limits.LightToolConcurrency != 4 {
		t.Fatalf("unexpected parallel defaults: %+v", limits)
	}
	limits.ShellConcurrency = 0
	saved, err := s.SaveRuntimeLimits(limits)
	if err != nil || saved.ShellConcurrency != 4 {
		t.Fatalf("zero shell concurrency should normalize to default: %+v %v", saved, err)
	}
	limits.ShellConcurrency = 17
	if _, err := s.SaveRuntimeLimits(limits); err == nil {
		t.Fatal("shell concurrency above 16 accepted")
	}
}
