package platform

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

var ctfFlagCandidatePattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9_-]{1,31}\{[^{}\r\n]{1,200}\}`)

var ctfFlagPrefixNoise = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true,
	"function": true, "return": true, "class": true, "else": true, "try": true,
	"do": true, "struct": true, "enum": true, "fn": true, "match": true,
	"loop": true, "main": true, "body": true, "html": true, "json": true,
	"array": true, "object": true, "map": true, "set": true, "def": true,
	"lambda": true, "with": true, "when": true, "foreach": true,
}

func plausibleCTFFlag(raw string) bool {
	raw = strings.TrimSpace(raw)
	open := strings.IndexByte(raw, '{')
	close := strings.LastIndexByte(raw, '}')
	if open <= 0 || close != len(raw)-1 || close <= open+1 {
		return false
	}
	prefix := raw[:open]
	inner := raw[open+1 : close]
	if len(prefix) < 2 || len(prefix) > 32 || len(inner) > 200 {
		return false
	}
	if ctfFlagPrefixNoise[strings.ToLower(prefix)] {
		return false
	}
	if strings.ContainsAny(inner, "`\"\\;()") {
		return false
	}
	trimmed := strings.TrimSpace(inner)
	if trimmed == "" || (strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">")) {
		return false
	}
	// Skip placeholders such as flag{...}, flag{***}, flag{???}.
	placeholder := strings.NewReplacer(".", "", "…", "", "*", "", "?", "", "x", "", "X", "", "_", "", "-", "").Replace(trimmed)
	return placeholder != ""
}

func findCTFFlagCandidates(texts ...string) []string {
	if !strings.Contains(strings.Join(texts, "\n"), "{") {
		return nil
	}
	seen := map[string]bool{}
	out := []string{}
	for _, text := range texts {
		for _, raw := range ctfFlagCandidatePattern.FindAllString(text, -1) {
			candidate := strings.TrimSpace(raw)
			if !plausibleCTFFlag(candidate) || seen[candidate] {
				continue
			}
			seen[candidate] = true
			out = append(out, candidate)
		}
	}
	return out
}

func findCTFFlagCandidate(texts ...string) string {
	if candidates := findCTFFlagCandidates(texts...); len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

// ctfFlagTracker remembers candidates already seen in the current run so
// repeated streaming deltas and tool output do not flood the evidence list.
type ctfFlagTracker struct {
	mu        sync.Mutex
	seen      map[string]bool
	candidate string
}

func newCTFFlagTracker() *ctfFlagTracker {
	return &ctfFlagTracker{seen: map[string]bool{}}
}

func (t *ctfFlagTracker) unseen(texts ...string) []string {
	if t == nil {
		return findCTFFlagCandidates(texts...)
	}
	candidates := findCTFFlagCandidates(texts...)
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []string
	for _, candidate := range candidates {
		if t.seen[candidate] {
			continue
		}
		t.seen[candidate] = true
		if t.candidate == "" {
			t.candidate = candidate
		}
		out = append(out, candidate)
	}
	return out
}

func (t *ctfFlagTracker) current() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.candidate
}

var ctfFlagHandoffMu sync.Mutex

func writeCTFFlagHandoff(workspace, candidate, source string) error {
	if strings.TrimSpace(workspace) == "" || strings.TrimSpace(candidate) == "" {
		return nil
	}
	ctfFlagHandoffMu.Lock()
	defer ctfFlagHandoffMu.Unlock()
	path := filepath.Join(workspace, "handoff", "ctf", "flag.json")
	if raw, err := os.ReadFile(path); err == nil {
		var previous struct {
			Flag   string `json:"flag"`
			Status string `json:"status"`
		}
		if json.Unmarshal(raw, &previous) == nil && strings.EqualFold(previous.Status, "verified") && previous.Flag != "" {
			return nil
		}
	}
	raw, err := json.MarshalIndent(map[string]string{
		"flag":       candidate,
		"status":     "candidate",
		"source":     source,
		"updated_at": now(),
	}, "", "  ")
	if err != nil {
		return err
	}
	return workspaceWrite(workspace, "handoff/ctf/flag.json", raw)
}

func applyCTFFlagCandidates(current *Task, candidates []string, source string) bool {
	if current == nil || len(candidates) == 0 || (taskPlatform(*current) != TaskPlatformCTF && current.Module != TaskModuleCTF) {
		return false
	}
	known := map[string]bool{}
	for _, ev := range current.Evidence {
		if ev.Kind != "ctf_flag_candidate" {
			continue
		}
		var item struct {
			Flag string `json:"flag"`
		}
		if json.Unmarshal([]byte(ev.Content), &item) == nil && item.Flag != "" {
			known[item.Flag] = true
		}
	}
	changed := false
	for _, raw := range candidates {
		candidate := strings.TrimSpace(raw)
		if candidate == "" {
			continue
		}
		if strings.TrimSpace(current.Flag) == "" {
			current.Flag = candidate
			event(current, "flag", "发现 CTF flag 候选并先记录为产出："+candidate+"（继续分析验证）")
			changed = true
		} else if current.Flag != candidate && !known[candidate] {
			event(current, "flag", "发现新的 CTF flag 候选："+candidate+"（当前产出保留 "+current.Flag+"，继续分析验证）")
			changed = true
		}
		if known[candidate] {
			continue
		}
		content, _ := json.MarshalIndent(map[string]string{
			"flag":        candidate,
			"source":      source,
			"status":      "candidate",
			"recorded_at": now(),
		}, "", "  ")
		current.Evidence = append(current.Evidence, Evidence{
			ID:        id("evidence"),
			Module:    current.Module,
			Kind:      "ctf_flag_candidate",
			Title:     "CTF flag 候选（宿主自动记录，继续验证）",
			Content:   string(content),
			CreatedAt: now(),
		})
		known[candidate] = true
		changed = true
	}
	return changed
}

func (rt *RuntimeIntegration) captureCTFFlagCandidates(taskID, workspace, source string, tracker *ctfFlagTracker, texts ...string) error {
	if tracker == nil {
		tracker = newCTFFlagTracker()
	}
	candidates := tracker.unseen(texts...)
	if len(candidates) == 0 {
		return nil
	}
	first := tracker.current()
	if err := writeCTFFlagHandoff(workspace, first, source); err != nil {
		return err
	}
	return rt.store.transaction(func(tx *sql.Tx) error {
		current, err := get[Task](tx, "task", taskID)
		if err != nil {
			return err
		}
		if !applyCTFFlagCandidates(&current, candidates, source) {
			return nil
		}
		return save(tx, "task", current.ID, current)
	})
}

func ctfFallbackResult(flag string) agentResult {
	var result agentResult
	result.Summary = "已发现并保留 CTF flag 候选；模型最终结果格式未通过，宿主按已记录产出收尾，未继续重复验证。"
	result.Steps = []string{"记录候选 flag 并保留执行输出与证据"}
	result.Dynamic.Status = "blocked"
	result.Dynamic.Detail = "已发现候选 flag 并记录为任务产出：" + strings.TrimSpace(flag) + "；最终结果格式整理未完成，请复核证据或恢复任务继续分析。"
	result.Flag = strings.TrimSpace(flag)
	return result
}

type CTFFlagNotification struct {
	TaskID    string `json:"task_id"`
	ProjectID string `json:"project_id"`
	TaskName  string `json:"task_name"`
	Flag      string `json:"flag"`
	Status    string `json:"status"`
	UpdatedAt string `json:"updated_at"`
}

// CTFFlagNotifications returns all CTF tasks that currently have a flag output,
// across projects and task scopes, so the UI can notify the user wherever they are.
func (s *Store) CTFFlagNotifications() ([]CTFFlagNotification, error) {
	out := []CTFFlagNotification{}
	err := s.transaction(func(tx *sql.Tx) error {
		tasks, err := list[Task](tx, "task")
		if err != nil {
			return err
		}
		for _, task := range tasks {
			if taskPlatform(task) != TaskPlatformCTF && task.Module != TaskModuleCTF {
				continue
			}
			// Include CTF tasks with an empty flag too so the renderer can
			// baseline them on startup and only pop up newly produced flags.
			out = append(out, CTFFlagNotification{TaskID: task.ID, ProjectID: task.ProjectID, TaskName: task.Name, Flag: strings.TrimSpace(task.Flag), Status: task.Status, UpdatedAt: task.UpdatedAt})
		}
		return nil
	})
	return out, err
}
