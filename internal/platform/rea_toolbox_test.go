package platform

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestREADefaultSkillAndToolboxMCP(t *testing.T) {
	files, err := defaultSkillFiles("reverse-engineer-anything")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 9 {
		t.Fatalf("expected 9 REA reference files, got %d", len(files))
	}
	for _, name := range []string{
		"references/android-applications.md",
		"references/native-and-artifacts.md",
		"references/javascript-applications.md",
		"references/runtime-observation.md",
		"references/desktop-build.md",
	} {
		if !strings.Contains(files[name], "#") {
			t.Fatalf("missing REA reference %s", name)
		}
	}
	skill, err := defaultAsset("skills/reverse-engineer-anything/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(skill, "rea-mcp") || !strings.Contains(skill, "/opt/hydrare-skills/reverse-engineer-anything") {
		t.Fatal("REA default skill is missing the HydraRe toolbox integration note")
	}

	mcp := toolboxMCPItems(t.TempDir())
	found := false
	for _, item := range mcp {
		if item.ID == "rea-mcp" {
			found = true
			if item.Command == "" || !strings.Contains(strings.Join(item.Args, " "), "rea mcp") {
				t.Fatalf("unexpected REA MCP entry: %+v", item)
			}
		}
	}
	if !found {
		t.Fatalf("toolbox MCP entries missing rea-mcp: %+v", mcp)
	}
	names := map[string]bool{}
	for _, item := range dockerToolNames {
		names[item.id] = true
	}
	if !names["rea"] {
		t.Fatal("docker tool version probe missing rea")
	}
}

func TestREASkillReferencesMaterializeInTaskWorkspace(t *testing.T) {
	s := testStore(t)
	project := executionProject(t, s, testProject(t, s))
	saveProvider(t, s)
	if _, err := EnsureRuntimeDefaults(s, Toolchain{}, false); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(project.ID, "REA references", "backend", "https://api.hydrare.test/x", "goal", TaskOptions{Mode: "native", Runtime: ExecutionSelection{ProviderID: "test"}})
	if err != nil {
		t.Fatal(err)
	}
	rt := NewRuntimeIntegration(s)
	defer rt.Close()
	spec, _, err := rt.prepare(task, "backend", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	skillPath := filepath.Join(spec.Workspace, ".agents", "skills", "reverse-engineer-anything", "SKILL.md")
	raw, err := os.ReadFile(skillPath)
	if err != nil || !strings.Contains(string(raw), "rea-mcp") {
		t.Fatalf("REA skill not materialized: %v", err)
	}
	for _, name := range []string{"android-applications.md", "native-and-artifacts.md", "runtime-observation.md"} {
		path := filepath.Join(spec.Workspace, ".agents", "skills", "reverse-engineer-anything", "references", name)
		if info, err := os.Stat(path); err != nil || info.IsDir() || info.Size() == 0 {
			t.Fatalf("REA reference %s not materialized: %v", name, err)
		}
	}
	foundWorkspaceEnv := false
	for _, entry := range spec.Env {
		if entry == "HYDRARE_WORKSPACE="+spec.Workspace {
			foundWorkspaceEnv = true
		}
	}
	if !foundWorkspaceEnv {
		t.Fatal("MCP and shell environment missing HYDRARE_WORKSPACE for the task workspace")
	}
}

func TestREASkillFilesPersistenceAndValidation(t *testing.T) {
	s := testStore(t)
	saved, err := s.SaveRuntime("skills", RuntimeInput{RuntimeItem: RuntimeItem{
		ID: "rea-test", Name: "REA test", Enabled: true, Content: "---\nname: rea-test\n---\nbody",
		Files: map[string]string{"references/guide.md": "reference guide"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if saved.Files["references/guide.md"] != "reference guide" {
		t.Fatalf("skill files not persisted: %+v", saved.Files)
	}
	updated, err := s.SaveRuntime("skills", RuntimeInput{RuntimeItem: RuntimeItem{ID: "rea-test", Name: "REA test", Enabled: true, Content: "---\nname: rea-test\n---\nupdated"}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Files["references/guide.md"] != "reference guide" {
		t.Fatalf("editing skill content dropped bundled references: %+v", updated.Files)
	}
	if _, err := s.SaveRuntime("skills", RuntimeInput{RuntimeItem: RuntimeItem{ID: "rea-bad", Name: "REA bad", Enabled: true, Content: "---\nname: rea-bad\n---\nbody", Files: map[string]string{"../escape.md": "x"}}}); err == nil {
		t.Fatal("unsafe skill reference path accepted")
	}
	var stored RuntimeItem
	if err := s.transaction(func(tx *sql.Tx) error {
		var e error
		stored, e = get[RuntimeItem](tx, "runtime_skills", "runtime_skills:rea-test")
		return e
	}); err != nil || stored.Files["references/guide.md"] != "reference guide" {
		t.Fatalf("stored skill lost files: %v", err)
	}
}
