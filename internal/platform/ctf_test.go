package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hydrare/internal/agent"
)

func TestCTFTaskCreatePrepareAndResult(t *testing.T) {
	s := testStore(t)
	p := testProject(t, s)
	saveProvider(t, s)
	if _, err := EnsureRuntimeDefaults(s, Toolchain{}, false); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(p.ID, "Web CTF 求解", TaskModuleCTF, "https://ctf.example.test", "获取 flag", TaskOptions{
		Platform:             TaskPlatformCTF,
		Mode:                 "native",
		CTFDirections:        []string{"web", "misc", "web"},
		ChallengeDescription: "flag 格式 flag{...}，访问首页寻找线索",
		Runtime:              ExecutionSelection{ProviderID: "test", Network: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if task.Platform != TaskPlatformCTF || task.Module != TaskModuleCTF || len(task.CTFDirections) != 2 || task.CTFDirections[0] != "web" || task.CTFDirections[1] != "misc" {
		t.Fatalf("CTF task fields not normalized: %+v", task)
	}
	if task.ChallengeDescription == "" || task.DeviceSerial != "" || task.Validation != nil || task.Flag != "" {
		t.Fatalf("unexpected CTF task state: %+v", task)
	}
	if task.Runtime == nil || task.Runtime.Agent.ID != "ctf-lead" || len(task.Runtime.Skills) != 31 {
		t.Fatalf("CTF runtime did not resolve ctf-lead and full capability catalog: %+v", task.Runtime)
	}
	for _, n := range task.Nodes {
		if n.Module != TaskModuleCTF && n.Kind != "report" {
			t.Fatalf("CTF node has wrong module: %+v", n)
		}
	}

	rt := NewRuntimeIntegration(s)
	defer rt.Close()
	spec, _, err := rt.prepare(task, TaskModuleCTF, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	agents, err := os.ReadFile(filepath.Join(spec.Workspace, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CTF 验收与交付", "ctf-mcp", "获取 flag", "Docker 工具容器"} {
		if !strings.Contains(string(agents), want) {
			t.Fatalf("CTF AGENTS.md missing %q", want)
		}
	}
	contextRaw, err := os.ReadFile(filepath.Join(spec.Workspace, "task-context.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contextRaw), "flag 格式 flag{...}") || !strings.Contains(string(contextRaw), `"ctf_directions"`) {
		t.Fatalf("task-context missing challenge description or directions: %s", contextRaw)
	}

	preflight, err := rt.TaskPreflight(context.Background(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if preflight.Platform != TaskPlatformCTF || preflight.DeviceRequired || preflight.Blocking {
		t.Fatalf("CTF preflight should not require Android device or block on missing sample: %+v", preflight)
	}

	if _, err = s.Action(task.ID, "start"); err != nil {
		t.Fatal(err)
	}
	var entry QueueEntry
	if err = s.transaction(func(tx *sql.Tx) error {
		var e error
		entry, e = get[QueueEntry](tx, moduleQueueKind, task.ID+"_"+TaskModuleCTF)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if entry.Status != "running" {
		t.Fatalf("CTF queue entry not dispatched: %+v", entry)
	}
	run := RuntimeRun{ID: id("run"), ProjectID: p.ID, TaskID: task.ID, QueueID: entry.ID, Module: TaskModuleCTF, AgentID: "ctf-lead", Status: "running", CreatedAt: now(), UpdatedAt: now()}
	result := agentResult{Summary: "成功读取 flag", Steps: []string{"访问首页并发现参数 id", "使用 UNION 查询读取 flag"}, Flag: "flag{synthetic}"}
	result.Dynamic.Status = "performed"
	result.Dynamic.Detail = "请求返回包含 flag{synthetic} 的响应"
	result.Findings = []agentFinding{{Title: "联合查询读取 flag", Severity: "medium", Description: "参数 id 存在 UNION 注入，响应包含 flag；已保存请求证据。"}}
	autoResumed, err := rt.persistRuntimeOutcome(task.ID, entry, run, result, nil, false, nil)
	if err != nil || autoResumed {
		t.Fatalf("CTF outcome commit failed: resumed=%v err=%v", autoResumed, err)
	}
	finished, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != "completed" || finished.Flag != "flag{synthetic}" || finished.Validation != nil || finished.GoalReview != nil {
		t.Fatalf("CTF task did not complete cleanly: %+v", finished)
	}
	if len(finished.Findings) != 1 || finished.Findings[0].Category != "ctf_result" || len(finished.Findings[0].Gates) != 0 {
		t.Fatalf("CTF finding was not isolated from vulnerability gates: %+v", finished.Findings)
	}
	if !strings.Contains(finished.Report, "flag{synthetic}") {
		t.Fatalf("initial CTF report missing flag: %s", finished.Report)
	}
	mutateTask(t, s, task.ID, func(task *Task) {
		task.ReportFiles = append(task.ReportFiles, TaskReportFile{
			ID: "reportfile_host_legacy_vuln", Module: "host", RunID: "runtime_run_legacy",
			Title: "宿主拼装正式报告", Kind: "analysis", Format: "markdown", Status: "host_assembled",
			Path: "artifacts/report-files/reportfile_host_legacy_vuln.md",
		})
	})
	finished, err = s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}

	if err = rt.generateCTFReport(context.Background(), finished, run.ID); err != nil {
		t.Fatal(err)
	}
	finished, err = s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	finalFiles := 0
	for _, file := range finished.ReportFiles {
		if file.Kind == "final" && file.Status == "published" {
			finalFiles++
		}
		if file.Module == "host" && file.Kind == "analysis" || file.Status == "host_assembled" {
			t.Fatalf("legacy host-assembled vulnerability report survived CTF writeup publish: %+v", file)
		}
	}
	if finalFiles != 2 || finished.ReportGeneration == nil || finished.ReportGeneration.Status != "completed" || finished.ReportGeneration.TemplateVersion != ctfReportTemplateVersion {
		t.Fatalf("CTF report export incomplete: files=%d generation=%+v", finalFiles, finished.ReportGeneration)
	}
	for _, want := range []string{
		"CTF Writeup 报告", "摘要（TL;DR）", "题目信息（Challenge）", "题目材料与初步分析（Recon / First look）",
		"关键解法与利用原理（Analysis）", "利用与求解步骤（Solution / Exploit）", "脚本、命令与 Payload 索引",
		"Flag 与验证（Flag & Verification）", "失败尝试与阻塞（Dead ends / Blockers）", "证据索引（Evidence）",
		"flag{synthetic}", "Web", "访问首页并发现参数 id",
	} {
		if !strings.Contains(finished.Report, want) {
			t.Fatalf("final CTF writeup missing %q: %s", want, finished.Report)
		}
	}
	for _, forbidden := range []string{"已确认漏洞", "敏感信息泄露", "产出文件清单", "待确认候选", "修复建议", "E1–E4"} {
		if strings.Contains(finished.Report, forbidden) {
			t.Fatalf("final CTF writeup still contains vulnerability-report wording %q: %s", forbidden, finished.Report)
		}
	}
	root, err := s.taskDirectory(finished)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range finished.ReportFiles {
		if file.Kind != "final" {
			continue
		}
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(file.Path))); err != nil || info.Size() == 0 {
			t.Fatalf("published CTF report file missing: %s %v", file.Path, err)
		}
	}
}

func TestCTFProgressHostReportUsesWriteupTemplate(t *testing.T) {
	s := testStore(t)
	p := testProject(t, s)
	saveProvider(t, s)
	if _, err := EnsureRuntimeDefaults(s, Toolchain{}, false); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(p.ID, "Pwn 进度报告", TaskModuleCTF, "node.example.test:1337", "获取 flag", TaskOptions{
		Platform: TaskPlatformCTF, Mode: "native", CTFDirections: []string{"pwn"},
		ChallengeDescription: "flag 格式 flag{...}，附件为一个 ELF 文件。",
		Runtime:              ExecutionSelection{ProviderID: "test", Network: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	mutateTask(t, s, task.ID, func(current *Task) {
		current.Status = "needs_evidence"
		current.Flag = "flag{candidate}"
	})
	rt := NewRuntimeIntegration(s)
	defer rt.Close()
	if err := rt.assembleProgressHostReport(task.ID, "runtime_run_progress", newSecretSet()); err != nil {
		t.Fatal(err)
	}
	current, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"CTF Writeup 进度报告", "摘要（TL;DR）", "题目信息（Challenge）", "题目材料与初步分析（Recon / First look）",
		"关键解法与利用原理（Analysis）", "利用与求解步骤（Solution / Exploit）", "脚本、命令与 Payload 索引",
		"Flag 与验证（Flag & Verification）", "失败尝试与阻塞（Dead ends / Blockers）", "证据索引（Evidence）",
		"宿主进度报告", "flag{candidate}",
	} {
		if !strings.Contains(current.Report, want) {
			t.Fatalf("CTF progress writeup missing %q: %s", want, current.Report)
		}
	}
	for _, forbidden := range []string{"宿主已按结构化事实拼装报告", "已确认漏洞", "敏感信息泄露", "产出文件清单", "待确认候选"} {
		if strings.Contains(current.Report, forbidden) {
			t.Fatalf("CTF progress report used vulnerability-report wording %q: %s", forbidden, current.Report)
		}
	}
	found := false
	for _, file := range current.ReportFiles {
		if file.RunID == "runtime_run_progress" && file.Title == "CTF 解题进度报告" && file.Kind == "analysis" && file.Status == "host_assembled" {
			found = true
		}
	}
	if !found {
		t.Fatalf("CTF progress host report not recorded: %+v", current.ReportFiles)
	}
	root, err := s.taskDirectory(current)
	if err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(root, "artifacts", "host-reports", "runtime_run_progress", "report.md")); err != nil || !strings.Contains(string(raw), "CTF Writeup 进度报告") {
		t.Fatalf("CTF progress report.md missing: %v %s", err, raw)
	}
}

func TestCTFTaskValidationAndDirectionRules(t *testing.T) {
	s := testStore(t)
	p := testProject(t, s)
	saveProvider(t, s)
	if _, err := EnsureRuntimeDefaults(s, Toolchain{}, false); err != nil {
		t.Fatal(err)
	}
	selection := ExecutionSelection{ProviderID: "test", Network: true}
	cases := []struct {
		name    string
		module  string
		entry   string
		options TaskOptions
	}{
		{"missing direction", TaskModuleCTF, "https://ctf.example.test", TaskOptions{Platform: TaskPlatformCTF, Mode: "native", Runtime: selection}},
		{"invalid direction", TaskModuleCTF, "https://ctf.example.test", TaskOptions{Platform: TaskPlatformCTF, Mode: "native", CTFDirections: []string{"web", "stego"}, Runtime: selection}},
		{"missing entry and sample", TaskModuleCTF, "", TaskOptions{Platform: TaskPlatformCTF, Mode: "native", CTFDirections: []string{"web"}, Runtime: selection}},
		{"ctf platform with backend module", "backend", "https://ctf.example.test", TaskOptions{Platform: TaskPlatformCTF, Mode: "native", Runtime: selection}},
		{"android platform with ctf module", TaskModuleCTF, "https://ctf.example.test", TaskOptions{Platform: TaskPlatformAndroid, Mode: "native", CTFDirections: []string{"web"}, Runtime: selection}},
	}
	for _, tc := range cases {
		if _, err := s.CreateTaskWithOptions(p.ID, tc.name, tc.module, tc.entry, "获取 flag", tc.options); err == nil {
			t.Fatalf("invalid CTF task accepted: %s", tc.name)
		}
	}
	sample := sampleInputFixture(t, s, "ctf-offline-sample")
	offline, err := s.CreateTaskWithOptions(p.ID, "离线逆向题", TaskModuleCTF, "", "获取 flag", TaskOptions{
		Platform:      TaskPlatformCTF,
		Mode:          "native",
		SampleID:      sample.ID,
		CTFDirections: []string{"reverse"},
		Runtime:       selection,
	})
	if err != nil {
		t.Fatal(err)
	}
	if offline.SampleID != sample.ID || offline.Entry != "" || len(offline.CTFDirections) != 1 || offline.CTFDirections[0] != "reverse" {
		t.Fatalf("offline CTF task fields lost: %+v", offline)
	}
}

func TestCTFToolboxMCPConfigured(t *testing.T) {
	items := toolboxMCPItems(t.TempDir())
	found := false
	for _, item := range items {
		if item.ID == "ctf-mcp" {
			found = true
			if item.Command == "" || !strings.Contains(strings.Join(item.Args, " "), "ctf-mcp") {
				t.Fatalf("unexpected CTF MCP entry: %+v", item)
			}
		}
	}
	if !found {
		t.Fatalf("toolbox MCP entries missing ctf-mcp: %+v", items)
	}
	names := map[string]bool{}
	for _, item := range dockerToolNames {
		names[item.id] = true
	}
	if !names["ctf-mcp"] {
		t.Fatal("docker tool version probe missing ctf-mcp")
	}
}

func TestCTFResultDecodeWithoutGoalReview(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{
		"summary": "已读取 flag", "steps": []string{"读取附件并解密"},
		"dynamic_validation": map[string]string{"status": "performed", "detail": "解密输出包含 flag"},
		"findings":           []any{}, "flag": "flag{decoded}",
	})
	result, err := decodeRuntimeResult(string(raw), false, false)
	if err != nil || result.Flag != "flag{decoded}" {
		t.Fatalf("CTF result without goal_review should decode: %+v %v", result, err)
	}
}

func TestCTFOpenCodeSkillsReplaceLegacyOrchestration(t *testing.T) {
	s := testStore(t)
	tc := Toolchain{}
	if _, err := EnsureRuntimeDefaults(s, tc, false); err != nil {
		t.Fatal(err)
	}
	m, err := loadDefaultManifest()
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, skill := range m.Skills {
		ids[skill.ID] = true
	}
	for _, want := range []string{"ctf-solver", "ctf-web", "ctf-reverse", "ctf-pwn", "ctf-misc", "ctf-crypto", "ctf-anti-honeypot"} {
		if !ids[want] {
			t.Fatalf("default manifest missing %s", want)
		}
	}
	if ids["ctf-orchestration"] {
		t.Fatal("legacy handwritten orchestration skill must not remain in manifest")
	}
	webFiles, err := defaultSkillFiles("ctf-web")
	if err != nil || len(webFiles["server-side.md"]) == 0 {
		t.Fatalf("opencode ctf-web supporting files missing: %v %v", len(webFiles), err)
	}
	solverFiles, err := defaultSkillFiles("ctf-solver")
	if err != nil || len(solverFiles["references/category-playbooks.md"]) == 0 {
		t.Fatalf("opencode ctf-solver references missing: %v", solverFiles)
	}
	anti, ok := runtimeItemByID(mustRuntimeItems(t, s, "skills"), "ctf-anti-honeypot")
	if !ok || !strings.Contains(anti.Content, "先保留，再判断") || !strings.Contains(anti.Content, "验证预算") {
		t.Fatalf("anti-honeypot default skill missing: %+v", anti)
	}
	lead, _ := runtimeItemByID(mustRuntimeItems(t, s, "agents"), "ctf-lead")
	if !strings.Contains(lead.Content, "ctf-solver") || !strings.Contains(lead.Content, "ctf-anti-honeypot") {
		t.Fatalf("ctf-lead prompt missing new default skills: %s", lead.Content)
	}

	// Simulate an untouched v39 store with the legacy built-in skill.
	legacy := RuntimeItem{ID: "ctf-orchestration", Name: "CTF 解题编排与 flag 交付", Content: "old bundled orchestration", Enabled: true, Builtin: true, BuiltinVersion: 39}
	if err := s.transaction(func(tx *sql.Tx) error {
		if err := save(tx, "runtime_skills", "runtime_skills:ctf-orchestration", legacy); err != nil {
			return err
		}
		meta, err := get[defaultsMeta](tx, "runtime_meta", "runtime_meta:defaults")
		if err != nil {
			return err
		}
		meta.Hashes["skills/ctf-orchestration"] = defaultItemHash(legacy)
		meta.KnownIDs = append(meta.KnownIDs, "skills/ctf-orchestration")
		return save(tx, "runtime_meta", "runtime_meta:defaults", meta)
	}); err != nil {
		t.Fatal(err)
	}
	report, err := EnsureRuntimeDefaults(s, tc, false)
	if err != nil {
		t.Fatal(err)
	}
	retired := false
	for _, key := range report.Retired {
		if key == "skills/ctf-orchestration" {
			retired = true
		}
	}
	if !retired {
		t.Fatalf("legacy orchestration skill was not retired: %+v", report.Retired)
	}
	if _, ok := runtimeItemByID(mustRuntimeItems(t, s, "skills"), "ctf-orchestration"); ok {
		t.Fatal("legacy orchestration skill still active")
	}
}

func TestCTFFlagNotificationsAcrossScopes(t *testing.T) {
	s := testStore(t)
	p := testProject(t, s)
	task, err := s.CreateTaskWithOptions(p.ID, "跨项目提示", TaskModuleCTF, "https://ctf.example.test", "获取 flag", TaskOptions{
		Platform: TaskPlatformCTF, CTFDirections: []string{"misc"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if items, err := s.CTFFlagNotifications(); err != nil || len(items) != 1 || items[0].TaskID != task.ID || items[0].Flag != "" {
		t.Fatalf("unexpected baseline flag feed: %+v %v", items, err)
	}
	if err := s.transaction(func(tx *sql.Tx) error {
		current, e := get[Task](tx, "task", task.ID)
		if e != nil {
			return e
		}
		current.Flag = "flag{global_notice}"
		current.Status = "running"
		return save(tx, "task", current.ID, current)
	}); err != nil {
		t.Fatal(err)
	}
	items, err := s.CTFFlagNotifications()
	if err != nil || len(items) != 1 || items[0].TaskID != task.ID || items[0].Flag != "flag{global_notice}" || items[0].ProjectID != p.ID {
		t.Fatalf("CTF flag notification missing: %+v %v", items, err)
	}
}

func TestCTFFlagDetection(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"response: flag{real_candidate}", "flag{real_candidate}"},
		{"FLAG: NSSCTF{fake_or_real}", "NSSCTF{fake_or_real}"},
		{`{"flag":"hkcert26{decoy_1}"}`, "hkcert26{decoy_1}"},
		{"placeholder flag{...} should not be surfaced", ""},
		{"function if(x){return y} no flag", ""},
		{"nothing here", ""},
	}
	for _, tc := range cases {
		if got := findCTFFlagCandidate(tc.text); got != tc.want {
			t.Fatalf("findCTFFlagCandidate(%q)=%q want %q", tc.text, got, tc.want)
		}
	}
}

func TestCTFImmediateFlagBecomesOutputWithoutFinalVerificationLoop(t *testing.T) {
	s := testStore(t)
	p := testProject(t, s)
	saveProvider(t, s)
	if _, err := EnsureRuntimeDefaults(s, Toolchain{}, false); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(p.ID, "CTF 即时产出", TaskModuleCTF, "https://ctf.example.test", "获取 flag", TaskOptions{
		Platform: TaskPlatformCTF, Mode: "native", CTFDirections: []string{"web"}, Runtime: ExecutionSelection{ProviderID: "test", Network: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()
	nativeTestRecorder(t, rt)
	calls := 0
	rt.run = func(ctx context.Context, spec agent.Spec, cb agent.Callbacks) (string, error) {
		calls++
		if err := cb.Thread("ctf-root"); err != nil {
			return "", err
		}
		if err := cb.Command(agent.CommandObservation{ID: "cmd-flag", ThreadID: "ctf-root", Command: "cat /tmp/flag", Output: "decoy output: flag{live_candidate}", CWD: spec.Workspace}); err != nil {
			return "", err
		}
		// The host must commit the candidate immediately while the task is running.
		live, e := s.Task(task.ID)
		if e != nil || live.Flag != "flag{live_candidate}" {
			t.Errorf("candidate was not immediately surfaced as task output: flag=%q err=%v", live.Flag, e)
		}
		return `{"summary":"已找到候选 flag，继续验证受限","steps":["执行命令读取输出"],"dynamic_validation":{"status":"blocked","detail":"输出包含候选 flag；仅做最小校验，不循环验证"},"findings":[],"flag":""}`, nil
	}
	if _, err = s.Action(task.ID, "start"); err != nil {
		t.Fatal(err)
	}
	rt.tick(context.Background())
	waitRuntime(t, rt)
	finished, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != "completed" || finished.Flag != "flag{live_candidate}" || calls != 1 {
		t.Fatalf("CTF task did not finish with immediate flag without repeated validation: calls=%d status=%s flag=%q", calls, finished.Status, finished.Flag)
	}
	foundEvidence := false
	for _, ev := range finished.Evidence {
		if ev.Kind == "ctf_flag_candidate" && strings.Contains(ev.Content, "flag{live_candidate}") {
			foundEvidence = true
		}
	}
	if !foundEvidence {
		t.Fatalf("candidate evidence missing: %+v", finished.Evidence)
	}
	root, err := s.taskDirectory(finished)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "handoff", "ctf", "flag.json"))
	if err != nil || !strings.Contains(string(raw), "flag{live_candidate}") {
		t.Fatalf("handoff flag file missing candidate: %v %s", err, raw)
	}
}

func TestCTFInvalidResultFallsBackToCapturedFlagInsteadOfResumeLoop(t *testing.T) {
	s := testStore(t)
	p := testProject(t, s)
	saveProvider(t, s)
	if _, err := EnsureRuntimeDefaults(s, Toolchain{}, false); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(p.ID, "CTF 格式异常保留产出", TaskModuleCTF, "https://ctf.example.test", "获取 flag", TaskOptions{
		Platform: TaskPlatformCTF, Mode: "native", CTFDirections: []string{"reverse"}, Runtime: ExecutionSelection{ProviderID: "test", Network: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()
	nativeTestRecorder(t, rt)
	calls := 0
	rt.run = func(ctx context.Context, spec agent.Spec, cb agent.Callbacks) (string, error) {
		calls++
		if err := cb.Thread("ctf-root"); err != nil {
			return "", err
		}
		if calls == 1 {
			if err := cb.Message(agent.MessageObservation{ThreadID: "ctf-root", TurnID: "t1", ItemID: "m1", Text: "找到候选 FLAG: flag{from_message}", Completed: true}); err != nil {
				return "", err
			}
		}
		return "not-json-output", nil
	}
	if _, err = s.Action(task.ID, "start"); err != nil {
		t.Fatal(err)
	}
	rt.tick(context.Background())
	waitRuntime(t, rt)
	finished, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if finished.Status != "completed" || finished.Flag != "flag{from_message}" {
		t.Fatalf("invalid final result should fall back to captured flag without requeue: status=%s flag=%q calls=%d", finished.Status, finished.Flag, calls)
	}
	var queue QueueEntry
	if err = s.transaction(func(tx *sql.Tx) error {
		var e error
		queue, e = get[QueueEntry](tx, moduleQueueKind, task.ID+"_"+TaskModuleCTF)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	if queue.Status != "completed" || queue.ContractResumeCount != 0 {
		t.Fatalf("host re-queued contract repair after flag was already captured: %+v", queue)
	}
	if calls > 4 {
		t.Fatalf("too many repeated repair calls after flag capture: %d", calls)
	}
}
