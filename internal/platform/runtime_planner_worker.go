package platform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// plannerWorkerPolicy adapts the ARTEX planner/worker separation to HydraRe:
// the root agent is the only planner that creates intents, while parallel
// delegated agents execute one intent each and report facts/evidence back.
// The plan is persisted in handoff/<module>/plan.json so a resumed run keeps
// its frontier and completed work instead of starting over.
func plannerWorkerPolicy(t Task, module string) string {
	if module == validationModule {
		return ""
	}
	if module == TaskModuleCTF || t.Module == TaskModuleCTF {
		return ctfPlannerWorkerPolicy(t, module)
	}
	moduleNameText := module
	if moduleNameText == "" {
		moduleNameText = t.Module
	}
	var b strings.Builder
	b.WriteString("\n\n## Planner / Worker 并行分析框架（ARTEX 风格，平台规则）\n")
	b.WriteString("主 Agent = Planner/Orchestrator，负责规划、派发、整合与验收；子 Agent = Worker，只执行被分配的一个 intent 并回报事实/证据/产物。Planner 是唯一新增 intent 的角色，不要把可并行的分析串行揽在自己手里。\n")
	b.WriteString("- 持久计划：维护 `handoff/" + moduleNameText + "/plan.json`（宿主已建初始模板）。每个 intent 至少含 `id`、`title`、`goal`、`inputs`、`output_dir`、`depends_on`、`status`（pending/running/done/failed/blocked）、`worker`、`result`、`evidence_ids`、`blockers`。每轮派发前读取计划与已有产物，收到结果后更新计划。\n")
	b.WriteString("- 标准循环：\n")
	b.WriteString("  1. 快速分诊（Planner 自己或一个轻量 Worker）：确认样本/目标类型、哈希、Manifest/入口、ABI/加固、已有情报与范围；写出初始 intents。不要在分诊后自己串行跑完所有反编译和代码分析。\n")
	b.WriteString("  2. 对互不依赖的 intent 立即用 `agent_spawn_batch` 并行派发（默认 4–6 个，单批最多 8 个；上限受运行设置约束）。每个 Worker 的简报写清：项目/任务与授权范围、唯一 intent、输入文件、独立输出目录 `artifacts/" + moduleNameText + "/intents/<intent-id>/`、禁止动作、完成条件、证据与返回结构（需要时传 `schema`）；独立任务用 `context:\"fresh\"`。\n")
	b.WriteString("  3. 依赖管理：只把依赖已满足的 intent 放进当前 frontier；需要前序产物的步骤不要提前派发。但可先并行不依赖前序产物的轨道：例如脱壳/全量反编译进行时，先分析 Manifest、JSB、字符串、SDK/凭证、配置、已有源码或静态入口。\n")
	b.WriteString("  4. 等待期间 Planner 处理整合、轻量协调和独立小任务，不重复 Worker 正在做的扫描。用 `agent_wait_any` 等待任一 Worker 完成，收到一个就立即更新 plan.json、合并证据/情报、去重、判断缺口，并派发后续不冲突的 intent，不必等整批 Worker 全部结束；`agent_answer`/`agent_list` 可查看运行状态，`agent_wait` 可等待指定 Worker。Worker 偏航用 `agent_send` 纠偏，卡死/无效用 `agent_stop`；不要重复派发同一职责的 Worker。\n")
	b.WriteString("  5. 全部 intent 完成或明确 blocked，且目标覆盖足够后，再汇总返回最终 JSON。Worker 结果只是证据材料，不直接等于动态验证通过；验证阶段仍按宿主规则执行。\n")
	b.WriteString("- 逆向样本并行轨道示例（按样本类型调整，不要机械照搬）：\n")
	b.WriteString("  - 脱壳/反编译：apktool/jadx、`decompile_start`/`reverse_tool_start`、REA `inspect_android_package`/`extract_artifact` 等，产出共享反编译目录与覆盖情况；\n")
	b.WriteString("  - 代码/JSB/API：Manifest、WebView/JSBridge、导出组件、入口路由、SDK/凭证/配置与已有源码分析；\n")
	b.WriteString("  - Native/加固：ABI、so、JNI、加固壳/反分析识别、REA native/artifact 分析；\n")
	b.WriteString("  - 动态/设备：同一设备同一时间只安排一个动态 Worker；不要与其他设备操作并行冲突；\n")
	b.WriteString("  - 证据/报告：整理证据 ID、覆盖缺口、复现材料与报告片段。\n")
	b.WriteString("  - 若某轨道依赖另一轨道产物，可先做该轨道不依赖产物的部分，等产物落盘后继续深挖，不要空等。\n")
	b.WriteString("- 服务端/通用任务同样适用：按端点、角色、参数、凭证、验证路径拆成互不依赖的 intent 并行推进；共享材料通过 workspace/evidence/handoff 传递。\n")
	b.WriteString("- 效率优先：独立工作不要为了省 token 或省事而串行单发；并行工具已支持 Shell 与外部 MCP 同时执行。但不要重复派发同职责 Worker，也不要让多个 Worker 同时修改同一输出文件或同一设备状态。\n")
	b.WriteString("- Worker 规则：只做简报中的单一 intent；复用共享输入与已有产物；只写自己的独立输出目录；返回 `summary`、`artifacts`、`evidence_ids`/`facts`、`blockers`、`next_hint`；发现新方向只写 `next_hint` 交给 Planner，不自行扩张；完成后立即结束。\n")
	return b.String()
}

func plannerWorkerChildPolicy() string {
	return "\n\n## Worker 执行约束（Planner / Worker 框架）\n当前是 Planner 派发的 Worker：只执行简报中的单一 intent，不扩展全局方向；复用共享输入与已有产物，只写分配的独立输出目录，不与其它 Worker 争用同一文件或同一设备动态状态；返回 summary、artifacts、evidence_ids/facts、blockers、next_hint；有结构化 schema 时用 reply 提交；完成后立即结束。\n"
}

func initialPlanDocument(t Task, module string) []byte {
	notes := "由主 Agent（Planner）维护：intents 包含 id/title/goal/inputs/output_dir/depends_on/status/worker/result/evidence_ids/blockers；Worker 只执行单个 intent。"
	if module == TaskModuleCTF {
		notes = "CTF Planner 维护：intents 包含 id/title/goal/direction/inputs/output_dir/depends_on/status/worker/result/evidence_ids/blockers；Worker 只执行单个 intent，flag 必须来自实际验证。"
	}
	raw, _ := json.MarshalIndent(map[string]any{
		"version":    1,
		"task_id":    t.ID,
		"module":     module,
		"goal_path":  "task-goal.md",
		"updated_at": now(),
		"intents":    []any{},
		"notes":      notes,
	}, "", "  ")
	return raw
}

// ensureInitialPlan preserves an existing plan across resumes/retries.
func ensureInitialPlan(workspace string, t Task, module string) error {
	relative := filepath.Join("handoff", module, "plan.json")
	path := filepath.Join(workspace, relative)
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return workspaceWrite(workspace, relative, initialPlanDocument(t, module))
}
