package platform

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"hydrare/internal/localtime"
	"hydrare/internal/reportdoc"
)

// ctfReportTemplateVersion invalidates old rendered CTF reports when the
// professional CTF writeup template changes.
const ctfReportTemplateVersion = 4

type ctfFindingView struct {
	Title       string
	Severity    string
	Description string
}

func ctfStatusLabel(status string) string {
	switch status {
	case "completed":
		return "已完成"
	case "blocked":
		return "已阻塞"
	case "needs_evidence":
		return "等待补证"
	case "waiting_user":
		return "等待人工处理"
	case "running":
		return "执行中"
	case "queued":
		return "排队中"
	case "paused":
		return "已暂停"
	case "failed":
		return "执行失败"
	case "cancelled":
		return "已取消"
	default:
		return status
	}
}

func ctfDynamicStatusLabel(status string) string {
	switch strings.TrimSpace(status) {
	case "performed":
		return "已执行实际验证"
	case "blocked":
		return "验证受阻"
	case "not_applicable":
		return "不适用"
	case "":
		return "未记录"
	default:
		return status
	}
}

func ctfSeverityLabel(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "critical":
		return "严重"
	case "high":
		return "高危"
	case "medium":
		return "中危"
	case "low":
		return "低危"
	case "info":
		return "信息"
	default:
		return firstNonEmpty(value, "信息")
	}
}

func trimCTFJSONFence(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	return strings.TrimSpace(raw)
}

// ctfResultFromTask recovers the latest structured CTF result from the native
// execution evidence; older task snapshots without it degrade gracefully.
func ctfResultFromTask(t Task) (agentResult, bool) {
	for i := len(t.Evidence) - 1; i >= 0; i-- {
		evidence := t.Evidence[i]
		if evidence.Module != TaskModuleCTF || (evidence.Kind != "native" && evidence.Kind != "validation_stage") {
			continue
		}
		raw := trimCTFJSONFence(evidence.Content)
		if raw == "" || !strings.HasPrefix(raw, "{") {
			continue
		}
		var result agentResult
		if json.Unmarshal([]byte(raw), &result) == nil && (result.Summary != "" || len(result.Steps) > 0 || result.Flag != "" || result.Dynamic.Detail != "") {
			return result, true
		}
	}
	return agentResult{}, false
}

func ctfSampleLabel(t Task) string {
	sampleID := strings.TrimSpace(t.SampleID)
	if sampleID == "" {
		return "未选择（Web 题目可仅使用靶机）"
	}
	label := sampleID
	for _, identity := range t.SampleIdentities {
		if identity.SampleID != sampleID {
			continue
		}
		if strings.TrimSpace(identity.SHA256) != "" {
			label += " · SHA-256 " + strings.TrimSpace(identity.SHA256)
		}
		if strings.TrimSpace(identity.Package) != "" {
			label += " · " + strings.TrimSpace(identity.Package)
		}
		break
	}
	return label
}

func ctfFindingViews(t Task, result agentResult) []ctfFindingView {
	views := make([]ctfFindingView, 0, len(t.Findings)+len(result.Findings))
	for _, finding := range t.Findings {
		title := strings.TrimSpace(finding.Title)
		if title == "" {
			continue
		}
		views = append(views, ctfFindingView{
			Title:       title,
			Severity:    ctfSeverityLabel(finding.Severity),
			Description: firstNonEmpty(strings.TrimSpace(finding.Description), "模型记录，待复核。"),
		})
	}
	if len(views) > 0 {
		return views
	}
	for _, finding := range result.Findings {
		title := strings.TrimSpace(finding.Title)
		if title == "" {
			continue
		}
		views = append(views, ctfFindingView{
			Title:       title,
			Severity:    ctfSeverityLabel(finding.Severity),
			Description: firstNonEmpty(strings.TrimSpace(finding.Description), "模型记录，待复核。"),
		})
	}
	return views
}

func ctfSteps(t Task, result agentResult) []string {
	steps := make([]string, 0, len(result.Steps))
	for _, step := range result.Steps {
		if trimmed := strings.TrimSpace(step); trimmed != "" {
			steps = append(steps, strings.TrimPrefix(trimmed, "- "))
		}
	}
	if len(steps) > 0 {
		return steps
	}
	for _, node := range t.Nodes {
		if nodeModule(t, node) == TaskModuleCTF && node.Kind == "analysis" {
			if title := strings.TrimSpace(node.Title); title != "" {
				steps = append(steps, title)
			}
		}
	}
	return steps
}

func ctfTLDR(t Task, result agentResult, findings []ctfFindingView) string {
	parts := []string{}
	if summary := strings.TrimSpace(result.Summary); summary != "" {
		tldr := summary
		if idx := strings.Index(tldr, "。"); idx >= 0 {
			tldr = strings.TrimSpace(tldr[:idx+len("。")])
		}
		if idx := strings.Index(tldr, "\n"); idx > 0 {
			tldr = strings.TrimSpace(tldr[:idx])
		}
		if tldr != "" {
			parts = append(parts, tldr)
		}
	}
	if len(findings) > 0 && strings.TrimSpace(findings[0].Title) != "" {
		parts = append(parts, "关键点："+truncateText(findings[0].Title, 240))
	}
	if strings.TrimSpace(t.Flag) != "" {
		parts = append(parts, "Flag 已产出并登记。")
	} else {
		parts = append(parts, "尚未获取 flag，当前保留进度与阻塞记录。")
	}
	if len(parts) == 0 {
		return "尚无结构化摘要；请参考下方题目信息、解题过程与证据索引。"
	}
	return strings.Join(parts, " ")
}

func ctfDynamicText(t Task, result agentResult) string {
	status := strings.TrimSpace(result.Dynamic.Status)
	detail := strings.TrimSpace(result.Dynamic.Detail)
	if detail == "" {
		for i := len(t.Nodes) - 1; i >= 0; i-- {
			node := t.Nodes[i]
			if nodeModule(t, node) == TaskModuleCTF && node.Kind == "dynamic" && strings.TrimSpace(node.Summary) != "" {
				detail = strings.TrimSpace(node.Summary)
				if status == "" {
					if head, _, ok := strings.Cut(detail, " · "); ok {
						status = strings.TrimSpace(head)
						detail = strings.TrimSpace(strings.TrimPrefix(detail, head+" · "))
					}
				}
				break
			}
		}
	}
	if detail == "" {
		return "尚无最终验证说明；请参考证据索引与工作区原始记录。"
	}
	return ctfDynamicStatusLabel(status) + "：" + detail
}

func ctfLimitations(result agentResult) []string {
	text := strings.TrimSpace(result.Dynamic.Detail)
	if text == "" {
		return nil
	}
	seen := map[string]bool{}
	out := []string{}
	add := func(line string) {
		line = strings.TrimSpace(strings.TrimLeft(line, "-•* "))
		if line == "" || seen[line] {
			return
		}
		seen[line] = true
		out = append(out, line)
	}
	for _, marker := range []string{"限制：", "限制:", "环境限制：", "受限说明：", "受阻：", "阻塞："} {
		if idx := strings.Index(text, marker); idx >= 0 {
			rest := text[idx+len(marker):]
			for _, line := range strings.Split(rest, "\n") {
				add(line)
			}
			break
		}
	}
	if len(out) == 0 && result.Dynamic.Status == "blocked" {
		add(text)
	}
	return out
}

func ctfGoalSummary(goal string) string {
	goal = strings.TrimSpace(goal)
	if goal == "" {
		return ""
	}
	block := goal
	if idx := strings.Index(block, "\n\n"); idx > 0 {
		block = block[:idx]
	}
	lines := make([]string, 0, 2)
	for _, line := range strings.Split(block, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "【") && strings.HasSuffix(line, "】") {
			continue
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func ctfScriptIndexRows() [][]string {
	return [][]string{
		{"产物类型", "工作区路径", "内容"},
		{"命令与终端输出", "artifacts/commands/、artifacts/commands.json", "Shell 命令原文、输出、退出状态与时间线"},
		{"执行证据与模型记录", "artifacts/evidence.json、evidence/", "已冻结的执行证据、模型记录与平台核验材料"},
		{"解题计划与 Flag 交接", "handoff/ctf/plan.json、handoff/ctf/flag.json", "Planner 维护的意图列表、状态与 flag 候选/最终值"},
		{"方向脚本与交互转录", "artifacts/ctf/intents/<intent>/exploit.py、transcript.txt、WRITEUP.md", "各方向 Worker 的利用脚本、Payload、原始交互转录与阶段记录"},
	}
}

func ctfDeadEnds(result agentResult) []string {
	out := ctfLimitations(result)
	seen := map[string]bool{}
	for _, line := range out {
		seen[line] = true
	}
	markers := []string{"失败", "受阻", "未成功", "拒绝连接", "超时", "connectionrefused", "不可用", "未执行", "failed"}
	for _, step := range result.Steps {
		line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(step), "- "))
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		matched := false
		for _, marker := range markers {
			if strings.Contains(lower, marker) {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		line = truncateText(line, 600)
		if !seen[line] {
			seen[line] = true
			out = append(out, line)
		}
	}
	return out
}

func ctfEvidenceTable(t Task) [][]string {
	rows := [][]string{{"证据 ID", "类型", "标题"}}
	if len(t.Evidence) == 0 {
		return rows
	}
	// Keep the most recent evidence records; the full archive remains in the workspace.
	start := 0
	if len(t.Evidence) > 24 {
		start = len(t.Evidence) - 24
	}
	for i := len(t.Evidence) - 1; i >= start; i-- {
		evidence := t.Evidence[i]
		rows = append(rows, []string{
			firstNonEmpty(evidence.ID, "未记录"),
			firstNonEmpty(evidence.Kind, "未分类"),
			truncateText(firstNonEmpty(evidence.Title, "未命名证据"), 200),
		})
	}
	return rows
}

func ctfProgressStatusBlocks(t Task, root, base string) []reportdoc.Block {
	blocks := []reportdoc.Block{{Kind: "heading", Level: 1, Text: "当前状态与阻塞"}}
	lines := []string{
		fmt.Sprintf("当前任务状态：%s（%s）。这是宿主进度报告，不是最终交付；任务恢复并完成后会生成正式的 CTF Writeup 报告。", ctfStatusLabel(t.Status), t.Status),
	}
	if strings.TrimSpace(t.Flag) != "" {
		lines = append(lines, "当前已产出并保留的 flag："+strings.TrimSpace(t.Flag))
	} else {
		lines = append(lines, "当前尚未产出 flag。")
	}
	seen := map[string]bool{}
	events := []string{}
	for i := len(t.Events) - 1; i >= 0 && len(events) < 6; i-- {
		item := t.Events[i]
		switch item.Kind {
		case "self_correction", "error", "needs_evidence", "paused", "model_blocked", "worker_start_failed", "report_error":
			message := truncateText(strings.TrimSpace(item.Message), 500)
			if message == "" || seen[message] {
				continue
			}
			seen[message] = true
			events = append(events, fmt.Sprintf("- %s · %s", localtime.Display(item.CreatedAt), message))
		}
	}
	if len(events) > 0 {
		lines = append(lines, "最近阻塞或恢复记录：")
		lines = append(lines, events...)
	} else {
		lines = append(lines, "暂无额外阻塞事件。")
	}
	for _, line := range lines {
		blocks = append(blocks, reportdoc.Block{Kind: "paragraph", Text: line})
	}
	return blocks
}

func ctfProgressFileBlocks(t Task, root, base string) []reportdoc.Block {
	paths := []string{
		"- 宿主进度报告：" + filepath.ToSlash(filepath.Join(root, base, "report.md")),
		"- 完整文件清单：" + filepath.ToSlash(filepath.Join(root, base, "files.tsv")),
		"- 命令原文：" + filepath.ToSlash(filepath.Join(root, base, "command-observations.json")),
	}
	return []reportdoc.Block{
		{Kind: "heading", Level: 1, Text: "宿主产出文件"},
		{Kind: "paragraph", Text: strings.Join(paths, "\n")},
	}
}

func ctfReportDocumentMode(t Task, progress bool, root, base string) reportdoc.Document {
	result, hasResult := ctfResultFromTask(t)
	findings := ctfFindingViews(t, result)
	flag := strings.TrimSpace(t.Flag)
	if flag == "" && hasResult {
		flag = strings.TrimSpace(result.Flag)
	}
	flagText := flag
	if flagText == "" {
		flagText = "尚未获取（等待继续解题或查看阻塞说明）"
	}
	entry := strings.TrimSpace(t.Entry)
	if entry == "" {
		entry = "未提供（离线题目，使用附件）"
	}
	metadata := [][]string{
		{"题目名称", strings.ReplaceAll(t.Name, "\n", " ")},
		{"任务 ID", t.ID},
		{"测试方向", ctfDirectionsText(t)},
		{"靶机 / 入口", entry},
		{"测试样本", ctfSampleLabel(t)},
		{"Flag", flagText},
		{"任务状态", ctfStatusLabel(t.Status)},
		{"报告生成时间", localtime.Display(now())},
	}
	desc := strings.TrimSpace(t.ChallengeDescription)
	if desc == "" {
		desc = "未提供题目描述。"
	}
	blocks := []reportdoc.Block{
		{Kind: "heading", Level: 1, Text: "摘要（TL;DR）"},
		{Kind: "paragraph", Text: ctfTLDR(t, result, findings)},
		{Kind: "heading", Level: 1, Text: "题目信息（Challenge）"},
		{Kind: "table", Widths: []int{2200, 6106}, Rows: metadata},
		{Kind: "heading", Level: 1, Text: "题目材料与初步分析（Recon / First look）"},
		{Kind: "paragraph", Text: "题目描述（原始材料，仅作记录）：\n" + truncateText(desc, 8000)},
	}
	if goal := ctfGoalSummary(t.Goal); goal != "" {
		blocks = append(blocks, reportdoc.Block{Kind: "paragraph", Text: "任务目标：" + goal})
	}
	if progress {
		blocks = append(blocks, ctfProgressStatusBlocks(t, root, base)...)
	}
	blocks = append(blocks, reportdoc.Block{Kind: "heading", Level: 1, Text: "关键解法与利用原理（Analysis）"})
	if len(findings) > 0 {
		for i, finding := range findings {
			blocks = append(blocks,
				reportdoc.Block{Kind: "heading", Level: 2, Text: fmt.Sprintf("%d. [%s] %s", i+1, finding.Severity, finding.Title)},
				reportdoc.Block{Kind: "paragraph", Text: finding.Description},
			)
		}
	} else {
		blocks = append(blocks, reportdoc.Block{Kind: "paragraph", Text: "尚无关键发现或线索记录。"})
	}
	blocks = append(blocks, reportdoc.Block{Kind: "heading", Level: 1, Text: "利用与求解步骤（Solution / Exploit）"})
	steps := ctfSteps(t, result)
	if len(steps) > 0 {
		for i, step := range steps {
			blocks = append(blocks, reportdoc.Block{Kind: "paragraph", Text: fmt.Sprintf("%d. %s", i+1, step)})
		}
	} else if strings.TrimSpace(t.Goal) != "" {
		blocks = append(blocks, reportdoc.Block{Kind: "paragraph", Text: "尚无已验证的执行步骤；当前仅保留任务目标与阻塞信息，请结合下方证据索引核对。"})
	} else {
		blocks = append(blocks, reportdoc.Block{Kind: "paragraph", Text: "尚无模型执行步骤记录。"})
	}
	blocks = append(blocks,
		reportdoc.Block{Kind: "heading", Level: 1, Text: "脚本、命令与 Payload 索引"},
		reportdoc.Block{Kind: "paragraph", Text: fmt.Sprintf("本任务留存 %d 条命令观察与 %d 条证据。下表均为相对任务工作区的原始产物，复现时以实际命令、响应、程序输出或解密结果为准。", len(t.Commands), len(t.Evidence))},
		reportdoc.Block{Kind: "table", Widths: []int{1500, 3000, 3806}, Rows: ctfScriptIndexRows()},
	)
	blocks = append(blocks,
		reportdoc.Block{Kind: "heading", Level: 1, Text: "Flag 与验证（Flag & Verification）"},
		reportdoc.Block{Kind: "code", Text: flagText},
		reportdoc.Block{Kind: "paragraph", Text: ctfDynamicText(t, result)},
	)
	blocks = append(blocks, reportdoc.Block{Kind: "heading", Level: 1, Text: "失败尝试与阻塞（Dead ends / Blockers）"})
	deadEnds := ctfDeadEnds(result)
	if len(deadEnds) > 0 {
		for _, line := range deadEnds {
			blocks = append(blocks, reportdoc.Block{Kind: "paragraph", Text: "- " + line})
		}
	} else {
		blocks = append(blocks, reportdoc.Block{Kind: "paragraph", Text: "本次执行记录未单列失败路径；复现时请结合工作区命令记录与证据索引核对。"})
	}
	blocks = append(blocks,
		reportdoc.Block{Kind: "heading", Level: 1, Text: "证据索引（Evidence）"},
		reportdoc.Block{Kind: "table", Widths: []int{3000, 1200, 4106}, Rows: ctfEvidenceTable(t)},
		reportdoc.Block{Kind: "heading", Level: 1, Text: "复盘与说明"},
		reportdoc.Block{Kind: "paragraph", Text: "本报告由 HydraRe 根据任务实际执行记录自动整理，采用 CTF Writeup 结构（题目元数据、TL;DR、题目材料与初步分析、关键解法、利用步骤、脚本索引、Flag 验证、失败尝试与证据索引）；所有结论以任务工作区中的命令记录、脚本、响应、转录与证据为准，未执行的动作不会记为成功。"},
	)
	if progress {
		blocks = append(blocks, ctfProgressFileBlocks(t, root, base)...)
	}
	title := "CTF Writeup 报告 - " + strings.ReplaceAll(t.Name, "\n", " ")
	subtitle := fmt.Sprintf("任务 %s · 平台 CTF · %s · 状态 %s", t.ID, ctfDirectionsText(t), ctfStatusLabel(t.Status))
	if progress {
		title = "CTF Writeup 进度报告 - " + strings.ReplaceAll(t.Name, "\n", " ")
		subtitle = fmt.Sprintf("宿主进度报告 · 任务 %s · 状态 %s · 生成时间 %s", t.ID, t.Status, localtime.Display(now()))
	}
	return reportdoc.Document{Title: title, Subtitle: subtitle, Blocks: blocks}
}

func ctfReportDocument(t Task) reportdoc.Document {
	return ctfReportDocumentMode(t, false, "", "")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func ctfReportMarkdown(t Task) []byte {
	return reportdoc.Markdown(ctfReportDocument(t))
}

func (rt *RuntimeIntegration) assembleCTFProgressHostReport(t Task, runID, root, base string) error {
	rawCommands, _ := json.MarshalIndent(t.Commands, "", "  ")
	if err := workspaceWrite(root, filepath.Join(base, "command-observations.json"), rawCommands); err != nil {
		return err
	}
	doc := ctfReportDocumentMode(t, true, root, base)
	raw := reportdoc.Markdown(doc)
	reportPath := filepath.Join(base, "report.md")
	manifestPath := filepath.Join(base, "files.tsv")
	if err := workspaceWrite(root, reportPath, raw); err != nil {
		return err
	}
	if err := writeHostFileManifest(root, manifestPath); err != nil {
		return err
	}
	hash := sha256.Sum256(raw)
	key := "reportfile_host_" + hex.EncodeToString(hash[:12])
	snapshotPath := filepath.Join("artifacts", "report-files", key+".md")
	if err := workspaceWrite(root, snapshotPath, raw); err != nil {
		return err
	}
	return rt.store.transaction(func(tx *sql.Tx) error {
		current, err := get[Task](tx, "task", t.ID)
		if err != nil {
			return err
		}
		if current.Status != t.Status {
			return nil
		}
		for _, file := range current.ReportFiles {
			if file.ID == key {
				return nil
			}
		}
		if len(current.ReportFiles) >= 32 {
			return bad("任务报告已达32份上限，原始文件仍保留")
		}
		current.ReportFiles = append(current.ReportFiles, TaskReportFile{
			ID: key, Module: "host", RunID: runID, Title: "CTF 解题进度报告", Kind: "analysis",
			Format: "markdown", Path: snapshotPath, SourcePath: reportPath, SHA256: hex.EncodeToString(hash[:]),
			Bytes: len(raw), Partial: current.Status != "completed", Status: "host_assembled", CreatedAt: now(),
		})
		current.Report = string(raw)
		markDeliveredReport(&current)
		event(&current, "host_report", "CTF 进度报告已按 CTF 模板生成，原始模型材料保留待复核")
		return save(tx, "task", current.ID, current)
	})
}

func (rt *RuntimeIntegration) generateCTFReport(ctx context.Context, t Task, runID string) (err error) {
	if t.Mode != "native" {
		return bad("正式报告导出仅用于真实执行任务")
	}
	if t.Status != "completed" && t.Status != "blocked" {
		return conflict("任务完成或进入阻塞终态后才能生成正式报告")
	}
	root, err := rt.store.taskDirectory(t)
	if err != nil {
		return err
	}
	if err = rt.store.freezeConfirmedEvidence(t.ID); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	doc := ctfReportDocument(t)
	markdown := reportdoc.Markdown(doc)
	word, err := reportdoc.DOCX(doc)
	if err != nil {
		return err
	}
	if t.ReportGeneration != nil && t.ReportGeneration.RoleID == "ctf-lead" && t.ReportGeneration.Status == "completed" && t.ReportGeneration.TemplateVersion == ctfReportTemplateVersion && finalReportsIntact(t, root) {
		return nil
	}
	job := ReportGeneration{ID: id("report"), RoleID: "ctf-lead", Status: "preparing", TemplateVersion: ctfReportTemplateVersion, StartedAt: now()}
	hash := sha256.Sum256(markdown)
	job.SourceHash = hex.EncodeToString(hash[:])
	if err = rt.storeReportJob(t.ID, job, "正在整理 CTF flag、步骤与证据"); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			job.Status, job.Error, job.EndedAt = "failed", err.Error(), now()
			_ = rt.storeReportJob(t.ID, job, "CTF 解题报告生成未完成，原始记录与工作区材料保留")
		}
	}()
	job.Status = "exporting"
	if err = rt.storeReportJob(t.ID, job, "正在生成 CTF 解题报告 Markdown 与 Word"); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	stamp := time.Now().In(localtime.Beijing).Format("20060102_150405")
	suffix := strings.TrimPrefix(job.ID, "report_")
	if suffix == job.ID || suffix == "" {
		suffix = job.ID
	}
	base := filepath.Join("result", "CTF解题报告_"+stamp+"_"+suffix)
	files := []TaskReportFile{}
	for _, output := range []struct {
		ext, format string
		raw         []byte
	}{{".md", "markdown", markdown}, {".docx", "docx", word}} {
		path := base + output.ext
		if err = workspaceWrite(root, path, output.raw); err != nil {
			return err
		}
		sum := sha256.Sum256(output.raw)
		portablePath := filepath.ToSlash(path)
		file := TaskReportFile{ID: id("reportfile"), Module: "host", RunID: runID, Title: "CTF 解题报告", Kind: "final", Format: output.format, Path: portablePath, SourcePath: portablePath, SHA256: hex.EncodeToString(sum[:]), Bytes: len(output.raw), Status: "published", CreatedAt: now()}
		files = append(files, file)
		job.FileIDs = append(job.FileIDs, file.ID)
	}
	job.Status, job.EndedAt = "completed", now()
	job.SummaryHash = reportSummaryHash(markdown)
	err = rt.store.transaction(func(tx *sql.Tx) error {
		current, e := get[Task](tx, "task", t.ID)
		if e != nil {
			return e
		}
		if current.Mode != "native" || (current.Status != "completed" && current.Status != "blocked") || current.ReportGeneration == nil || current.ReportGeneration.ID != job.ID {
			return conflict("任务状态已变化，未发布过期 CTF 报告")
		}
		// Remove obsolete final pairs and earlier host-assembled partial reports
		// (including legacy vulnerability-template snapshots) once the real CTF
		// report is published.
		current.ReportFiles = slices.DeleteFunc(current.ReportFiles, func(f TaskReportFile) bool {
			return f.Kind == "final" || (f.Module == "host" && f.Kind == "analysis")
		})
		current.ReportFiles = append(current.ReportFiles, files...)
		current.Report, current.ReportGeneration = string(markdown), &job
		markDeliveredReport(&current)
		event(&current, "report", "CTF 解题报告已生成到任务 result/：Markdown、Word，按专业 CTF 模板包含 flag、步骤、关键发现、验证与证据索引")
		return save(tx, "task", current.ID, current)
	})
	return err
}
