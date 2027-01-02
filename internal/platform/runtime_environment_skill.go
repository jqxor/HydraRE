package platform

import (
	"fmt"
	"runtime"
	"strings"
)

const (
	runtimeEnvironmentSkillID   = "runtime-environment"
	runtimeEnvironmentSkillName = "运行环境"
)

// runtimeEnvironmentSkillMarkdown builds the auto-loaded 运行环境 skill. The
// environment is detected once by the host and injected into the initial
// prompt (and written under .agents/skills for later reading), so agents do not
// spend their first turns running pwd/ls/which/--version probes.
func (rt *RuntimeIntegration) runtimeEnvironmentSkillMarkdown(t Task, module string, b *RuntimeBundle, tc Toolchain, shellBackend, workspace, home, temp string, lazyMCP bool) string {
	versions := rt.cachedEnvironmentVersions(tc)
	rows := make([]versionCheck, 0, len(tc.Tools))
	if len(versions) > 0 {
		rows = versions
	} else {
		for _, tool := range tc.Tools {
			result := "未找到可用工具"
			if tool.Available {
				result = "已发现（版本未缓存）"
			}
			rows = append(rows, versionCheck{Name: tool.Name, Result: result, Source: "host"})
		}
	}
	shellLabel := map[string]string{
		"host":   "宿主环境",
		"docker": "Docker 工具容器",
		"wsl":    "WSL Linux 环境",
		"":       "默认工具环境",
	}[shellBackend]
	if shellLabel == "" {
		shellLabel = "默认工具环境"
	}
	syntax := "POSIX sh"
	if shellBackend == "host" && runtime.GOOS == "windows" {
		syntax = "PowerShell（Windows 宿主）"
	} else if shellBackend == "" && runtime.GOOS == "windows" {
		syntax = "PowerShell（Windows 宿主）"
	}
	network := "禁止（仅本地工作区与本地工具）"
	if b != nil && b.Selection.Network {
		network = "允许（遵守项目授权范围）"
	}
	guard := "关闭"
	if b != nil && b.Selection.guardEnabled() {
		guard = "开启（工具调用经宿主护栏审批）"
	}
	var out strings.Builder
	out.WriteString("---\n")
	out.WriteString("name: " + runtimeEnvironmentSkillName + "\n")
	out.WriteString("description: 当前任务已探测并准备好的运行环境、Shell 后端、工作区路径、可用工具与按需能力入口（开始任何分析前先读本 Skill，环境已准备，禁止重复探索环境）\n")
	out.WriteString("---\n\n")
	out.WriteString("# 运行环境（启动时自动加载）\n\n")
	out.WriteString("> 本 Skill 由宿主在任务开始时自动探测并准备。开始任何分析、读取文件或调用工具前，先读本运行环境、`task-context.json`、`task-goal.md` 与阶段交接清单。环境已就绪，除非某个工具在实际调用中报错、版本不匹配或切换设备，否则不要再用 `pwd`、`ls`、`which`、`where`、`--version`、`python --version`、`adb devices`、`adb get-state`、`adb getprop` 等命令反复探索环境。\n\n")
	out.WriteString("> 设备状态以 `task-context.json` 的当前 `device_serial`、最新 `device_status` 或 `device_environment_scan` 的实际返回为准；旧轮次、旧 handoff、旧 checkpoint 或子 Agent 简报中的“设备离线 / 未授权 / 未就绪”历史结论不得直接沿用，除非当前刷新仍返回同一错误。\n\n")
	out.WriteString("## 基础环境\n")
	fmt.Fprintf(&out, "- 宿主系统：%s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&out, "- 任务平台：%s；执行模块：%s\n", taskPlatformLabel(taskPlatform(t)), moduleName(module))
	fmt.Fprintf(&out, "- Shell 后端：%s；命令语法：%s\n", shellLabel, syntax)
	fmt.Fprintf(&out, "- 工作区：`%s`\n", workspace)
	fmt.Fprintf(&out, "- Agent 目录：`%s`；临时目录：`%s`（也可用 `HYDRARE_TEMP_DIR` / `TMPDIR`）\n", home, temp)
	fmt.Fprintf(&out, "- 联网：%s；工具护栏：%s\n", network, guard)
	out.WriteString("\n## 本机工具（宿主已探测，可直接使用）\n")
	available := 0
	for _, row := range rows {
		result := strings.TrimSpace(row.Result)
		if result == "" {
			result = "已发现"
		}
		name := strings.TrimSpace(row.Name)
		if name == "" {
			continue
		}
		if strings.Contains(result, "未找到") {
			continue
		}
		fmt.Fprintf(&out, "- %s：%s", name, result)
		for _, tool := range tc.Tools {
			if tool.Name == name && tool.Available && strings.TrimSpace(tool.Path) != "" && len(tool.Path) < 180 {
				fmt.Fprintf(&out, "（`%s`）", tool.Path)
				break
			}
		}
		out.WriteString("\n")
		available++
	}
	if available == 0 {
		out.WriteString("- 未发现带有版本输出的常用工具；以 Shell 实际可用命令为准，但也不要重复探测，直接使用平台工具与 MCP。\n")
	}
	missing := []string{}
	seenMissing := map[string]bool{}
	for _, row := range rows {
		if row.Name != "" && strings.Contains(row.Result, "未找到") && !seenMissing[row.Name] {
			seenMissing[row.Name] = true
			missing = append(missing, row.Name)
		}
	}
	if len(missing) > 0 {
		fmt.Fprintf(&out, "- 未找到：%s（不要反复查找；需要时直接使用可用替代方案或在结果中说明限制）\n", strings.Join(missing, "、"))
	}
	out.WriteString("\n## 路径与文件速查\n")
	out.WriteString("- 任务目标：`task-goal.md`；任务上下文：`task-context.json`；执行规则：`AGENTS.md`。\n")
	fmt.Fprintf(&out, "- 阶段交接：`handoff/%s/`（context.json、plan.json、resume.md、checkpoint.md）；记录目录：`artifacts/`、`evidence/`。\n", module)
	out.WriteString("- 情报/知识入口：`intelligence/README.md`、`knowledge/README.md`；原始证据优先保存到 `artifacts/` 或 `evidence/`。\n")
	out.WriteString("\n## 按需加载 Skills 与 MCP（禁止启动时全量载入）\n")
	out.WriteString("- **Skills 按需加载**：会话启动时不再扫描或列出全部 Skill 正文。只在执行当前方向前读取需要的单个 Skill：`mcp-hydrare_intel skill_load -j '{\"id\":\"<skill-id>\",\"reason\":\"...\"}'` 或 `read` 读取 `.agents/skills/<skill-id>/SKILL.md`。Skill 清单与路径见 `handoff/<模块>/context.json` 的 resources，也可按需查看 `.agents/skills/` 目录；不要一次读取全部 Skill 或预加载无关方向。\n")
	if lazyMCP && b != nil && len(b.MCP) > 0 {
		ids := make([]string, 0, len(b.MCP))
		for _, item := range b.MCP {
			if strings.TrimSpace(item.ID) != "" {
				ids = append(ids, item.ID)
			}
		}
		out.WriteString("- **外部 MCP 懒加载**：以下 MCP 服务不会随会话启动，只在需要时由对应工具按需启动并复用连接：")
		out.WriteString(strings.Join(ids, "、"))
		out.WriteString("。\n")
		out.WriteString("  - 查看可用服务：`mcp-hydrare_intel mcp_list`（或对应 `mcp__hydrare_intel_mcp_list` 工具）。\n")
		out.WriteString("  - 查看某服务工作：`mcp-hydrare_intel mcp_tools -j '{\"server\":\"<id>\",\"query\":\"<关键词>\",\"tool\":\"<可选精确工具>\"}'`。首次调用会启动对应容器/服务，之后复用，不要一次性查询/启动所有服务。\n")
		out.WriteString("  - 调用工具：`mcp-hydrare_intel mcp_call -j '{\"server\":\"<id>\",\"tool\":\"<tool>\",\"arguments\":{...}}'`。按当前步骤需要选择最小工具集，未用到的 MCP 不要启动。\n")
	} else if b != nil && len(b.MCP) > 0 {
		out.WriteString("- 当前任务外部 MCP 按需使用；优先使用对应的宿主 MCP 命名空间/工具，失败时改用可用 Shell 工具并记录原因。\n")
	}
	out.WriteString("- 宿主情报/工作流工具同样通过 `mcp-hydrare_intel <tool> -j '<json>'` 或工具目录中的 `mcp__hydrare_intel_<tool>` 调用；以当前工具列表实际形态为准。\n")
	out.WriteString("- 宿主已缓存工具版本与环境信息；只在单项工具实际报错、版本不匹配或任务明确要求重新检测时才重新探测该单项。\n")
	return out.String()
}

// runtimeEnvironmentPolicy is injected near the top of the root, role and
// subagent prompts so every agent reads the host-prepared environment first
// instead of repeating discovery on its own.
func runtimeEnvironmentPolicy() string {
	return "\n## 先读运行环境，再开始工作（平台强制规则）\n" +
		"- 宿主已在任务启动时探测并准备好运行环境：OS、Shell 后端、工作区路径、已安装工具及版本、联网与护栏、样本与设备状态。开始任何分析、文件读取或工具调用前，先读本文件中的“运行环境”段（AGENTS.md 已自动注入）、`.agents/skills/runtime-environment/SKILL.md`、`task-context.json`、`task-goal.md` 与 `handoff/<模块>/context.json` / `resume.md`。\n" +
		"- 禁止重复环境探索：不要为确认环境再次运行 `pwd`、`ls`、`which`、`where`、`--version`、`python --version`、`adb devices`、`adb get-state`、`adb getprop` 等探测命令，也不要在任务开始时重新读取全部工具、角色或 Skill 目录。\n" +
		"- 仅当工具实际调用报错、版本或路径不匹配、切换设备，或任务明确要求重新检测时，才核对对应单项；核对结果直接用于推进任务。\n" +
		"- 设备状态以 `task-context.json` 的当前 `device_serial`、`device_status` 或最新 `device_environment_scan` 的实际返回为准。不要沿用旧轮次、旧 handoff、旧 checkpoint 或子 Agent 简报中的“设备离线 / 未授权 / 未就绪”历史结论；只有当前刷新仍返回同一错误时才记为阻塞。\n" +
		"- 运行环境 Skill 与 `task-context.json` 已给出的信息直接使用，不再向用户或工具重复确认；遇到缺项或报错时记录具体错误与下一步，不把时间花在重复探测上。\n"
}

// runtimeEnvironmentSkillFile returns the frontmatter-preserved skill file
// written to .agents/skills/runtime-environment/SKILL.md.
func runtimeEnvironmentSkillFile(markdown string) []byte {
	return []byte(markdown)
}

func runtimeEnvironmentSkillInjected(markdown string) string {
	// Strip YAML frontmatter before inserting into the prompt body; the prompt
	// already has enough structure without duplicating metadata markers.
	body := markdown
	if strings.HasPrefix(body, "---\n") {
		if end := strings.Index(body[4:], "\n---\n"); end >= 0 {
			body = body[4+end+5:]
		}
	}
	return "\n\n" + strings.TrimSpace(body) + "\n"
}
