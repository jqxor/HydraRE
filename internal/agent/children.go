package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"hydrare/internal/agent/contract"
	"hydrare/internal/agent/tool"
	"hydrare/internal/storage"
)

// ErrSubagentTimeout is returned when a parent has waited longer than the
// task's delegation grace. The task is interrupted with a resumable error
// instead of hanging forever on a child that never returns.
var ErrSubagentTimeout = errors.New("等待子 Agent 超时")

type delegationBudget struct {
	mu       sync.Mutex
	tokens   int64
	reserved int64
}

func (b *delegationBudget) reserve(tokens int64) error {
	if b == nil || b.tokens <= 0 {
		return nil
	}
	if tokens <= 0 {
		tokens = 50_000
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.reserved+tokens > b.tokens {
		return fmt.Errorf("委派 token 预算已耗尽（已预留 %d / 上限 %d）", b.reserved, b.tokens)
	}
	b.reserved += tokens
	return nil
}

func (b *delegationBudget) addUsage(usage contract.Usage) {
	if b == nil || b.tokens <= 0 {
		return
	}
	b.mu.Lock()
	b.reserved += usage.Total
	b.mu.Unlock()
}

type childOptions struct {
	Name         string
	Instructions string
	Model        string
	Context      string
	Tools        []string
	Schema       json.RawMessage
	Wait         bool
	Once         bool
	MaxSteps     int
	BudgetTokens int64
}

func (e *engine) restoreChildren() error {
	states, err := e.store.ListChildren(e.state.ID)
	if err != nil {
		return err
	}
	e.team.mu.Lock()
	defer e.team.mu.Unlock()
	for _, state := range states {
		if state.ParentID != e.state.ID || e.team.children[state.ID] != nil {
			continue
		}
		full, err := e.store.Load(state.ID)
		if err != nil {
			return err
		}
		c := &child{
			id: state.ID, parent: state.ParentID, role: state.RoleID, name: state.RoleID,
			model: state.Model, tools: state.Tools, generation: state.Generation,
			done: make(chan struct{}), cancel: func() {},
		}
		for i := len(full.Messages) - 1; i >= 0; i-- {
			if full.Messages[i].Role == "assistant" {
				c.result = full.Messages[i].Text
				break
			}
		}
		if full.Phase != "completed" {
			c.err = childInterruptedError(full)
		}
		c.delivered.Store(e.state.Delivered[c.id] >= c.generation)
		close(c.done)
		e.team.children[c.id] = c
	}
	return nil
}

func childInterruptedError(state contract.State) error {
	if state.Dispatching != "" && !recoverableUnknownTool(state) {
		return fmt.Errorf("child interrupted; use agent_resume after reconciling unknown tool %s", state.Dispatching)
	}
	return fmt.Errorf("child interrupted; use agent_resume to continue")
}

func (e *engine) launchChild(ctx context.Context, id, roleID, prompt, assignment string, generation int64, opts childOptions) (contract.ToolResult, error) {
	role, err := e.resolveRole(roleID, opts)
	if err != nil {
		return contract.ToolResult{}, err
	}
	if err := e.team.budget.reserve(opts.BudgetTokens); err != nil {
		return contract.ToolResult{}, err
	}
	childCtx, cancel := context.WithCancel(ctx)
	parent := e.state.ID
	c := &child{
		id: id, parent: parent, role: role.ID, name: opts.Name,
		model: opts.Model, tools: append([]string(nil), opts.Tools...), generation: generation,
		once: opts.Once, wait: opts.Wait, startedAt: time.Now(),
		done: make(chan struct{}), cancel: cancel,
	}
	if c.name == "" {
		c.name = role.Name
	}
	if c.name == "" {
		c.name = id
	}
	e.team.mu.Lock()
	if old := e.team.children[id]; old != nil {
		select {
		case <-old.done:
		default:
			e.team.mu.Unlock()
			cancel()
			return contract.ToolResult{}, fmt.Errorf("agent is still running")
		}
	} else if activeChildCount(e.team.children) >= e.team.maxChildren {
		e.team.mu.Unlock()
		cancel()
		return contract.ToolResult{}, fmt.Errorf("agent queue capacity reached (%d)", e.team.maxChildren)
	}
	e.team.children[id] = c
	e.team.mu.Unlock()
	emit := func(kind, status, text string) error {
		if e.cb.Subagent == nil {
			return nil
		}
		return e.cb.Subagent(SubagentEvent{AssignmentID: assignment, Prompt: prompt, Tool: "agent_spawn", ThreadID: id, ParentThreadID: parent, Role: role.ID, Nickname: c.name, Kind: kind, Status: status, Text: text})
	}
	if err := emit("assignment", "running", ""); err != nil {
		c.err = err
		cancel()
		close(c.done)
		return contract.ToolResult{}, err
	}
	if err := emit("started", "running", ""); err != nil {
		c.err = err
		cancel()
		close(c.done)
		return contract.ToolResult{}, err
	}
	spec := e.spec
	spec.onActivity = e.touch
	spec.ThreadID = id
	spec.RoleID = role.ID
	spec.AssignmentID = assignment
	spec.ParentID = parent
	spec.TraceID = e.state.TraceID
	spec.Prompt = prompt
	spec.System = role.Instructions
	spec.Depth++
	spec.ToolAllowlist = append([]string(nil), opts.Tools...)
	spec.DelegationTokens = 0
	spec.ReplySchema = nil
	if opts.Model != "" {
		spec.Model = opts.Model
		if e.spec.ProviderFor != nil {
			spec.Provider = e.spec.ProviderFor(opts.Model)
		}
	}
	if len(opts.Schema) > 0 {
		var schema map[string]any
		if err := json.Unmarshal(opts.Schema, &schema); err != nil {
			c.err = fmt.Errorf("reply schema is not a JSON object")
			cancel()
			close(c.done)
			return contract.ToolResult{}, c.err
		}
		spec.ReplySchema = schema
		spec.Reply = func(raw json.RawMessage) error {
			c.mu.Lock()
			defer c.mu.Unlock()
			if len(c.reply) > 0 {
				return fmt.Errorf("reply already submitted")
			}
			c.reply = append(json.RawMessage(nil), raw...)
			return nil
		}
	}
	callbacks := e.cb
	callbacks.Thread = nil
	if !e.team.life.Go(func(_ context.Context) {
		defer close(c.done)
		defer cancel()
		result, runErr := run(childCtx, spec, callbacks, e.team)
		c.mu.Lock()
		c.result, c.err = result, runErr
		if c.err == nil && len(opts.Schema) > 0 && len(c.reply) == 0 {
			c.err = fmt.Errorf("子 Agent 未调用 reply 返回结构化结果")
		}
		if len(c.reply) > 0 {
			c.result = string(c.reply)
		}
		c.finishedAt = time.Now()
		status := "completed"
		if c.err != nil {
			status = "failed"
			if childCtx.Err() != nil {
				status = "cancelled"
			}
		}
		text := c.result
		emitErr := c.err
		c.mu.Unlock()
		if err := emit("turn", status, text); err != nil && emitErr == nil {
			c.mu.Lock()
			c.err = err
			c.mu.Unlock()
		}
	}) {
		c.err = context.Canceled
		cancel()
		close(c.done)
		return contract.ToolResult{}, context.Canceled
	}
	return contract.ToolResult{Text: c.id}, nil
}

func (e *engine) resolveRole(roleID string, opts childOptions) (Role, error) {
	for _, role := range e.spec.Roles {
		if role.ID == roleID {
			if len(opts.Instructions) > 0 {
				role.Instructions = opts.Instructions
			}
			return role, nil
		}
	}
	if strings.TrimSpace(opts.Instructions) == "" {
		catalog := make([]string, 0, len(e.spec.Roles))
		for _, role := range e.spec.Roles {
			catalog = append(catalog, role.ID+"（"+role.Name+"）")
		}
		return Role{}, fmt.Errorf("unknown agent role %q; available: %s; pass instructions to define an ad-hoc role", roleID, strings.Join(catalog, ", "))
	}
	name := strings.TrimSpace(roleID)
	if name == "" {
		name = opts.Name
	}
	if name == "" {
		name = "adhoc"
	}
	sum := sha256.Sum256([]byte(name + "\x00" + opts.Instructions))
	return Role{
		ID:           "adhoc-" + hex.EncodeToString(sum[:6]),
		Name:         name,
		Instructions: "子 Agent 的结论仅作为证据材料，不得决定根任务完成。\n" + opts.Instructions,
		Tools:        append([]string(nil), opts.Tools...),
		Model:        opts.Model,
	}, nil
}

func (e *engine) registerAgents(add func(string, string, map[string]any, bool, bool, func(context.Context, contract.Call) (contract.ToolResult, error))) {
	canSpawn := len(e.spec.Roles) > 0 && (e.spec.MaxDepth < 0 || e.spec.Depth < e.spec.MaxDepth)
	catalog := ""
	for _, r := range e.spec.Roles {
		catalog += r.ID + ": " + r.Name + "\n"
	}
	if canSpawn {
		add("agent_spawn", "派发独立子Agent。默认异步：返回 id，结果完成后自动注入；wait=true 时同步等结果；once=true 返回后归档。role 可用预置角色，也可只给 instructions 定义临时专家。可选角色：\n"+catalog,
			tool.Object(map[string]any{
				"name":         tool.String(),
				"role":         tool.String(),
				"task":         tool.String(),
				"prompt":       tool.String(),
				"instructions": tool.String(),
				"context":      map[string]any{"type": "string", "enum": []string{"fresh", "fork"}},
				"fork_context": map[string]any{"type": "boolean"},
				"model":        tool.String(),
				"tools":        map[string]any{"type": "array", "items": tool.String()},
				"max_steps":    map[string]any{"type": "integer", "minimum": 1},
				"budget":       map[string]any{"type": "object", "properties": map[string]any{"tokens": map[string]any{"type": "integer"}}},
				"wait":         map[string]any{"type": "boolean"},
				"once":         map[string]any{"type": "boolean"},
				"schema":       map[string]any{"type": "object"},
			}), false, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
				opts, task, err := parseSpawn(call.Arguments)
				if err != nil {
					return contract.ToolResult{}, err
				}
				result, err := e.launchChild(ctx, contract.ID("session"), opts.role, task, call.ID, 1, opts.options)
				if err != nil {
					return contract.ToolResult{}, err
				}
				if opts.options.Wait {
					return e.waitChild(ctx, result.Text, 0)
				}
				return result, nil
			})
		add("agent_spawn_batch", "并行派发多个独立子Agent（最多 8 个），默认异步；每项参数同 agent_spawn。", tool.Object(map[string]any{
			"tasks": map[string]any{"type": "array", "minItems": 1, "maxItems": 8, "items": map[string]any{"type": "object"}},
		}, "tasks"), false, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
			var a struct {
				Tasks []json.RawMessage `json:"tasks"`
			}
			if err := json.Unmarshal(call.Arguments, &a); err != nil {
				return contract.ToolResult{}, err
			}
			if len(a.Tasks) == 0 || len(a.Tasks) > 8 {
				return contract.ToolResult{}, fmt.Errorf("tasks 必须为 1-8 项")
			}
			names := make([]string, 0, len(a.Tasks))
			for _, raw := range a.Tasks {
				opts, task, err := parseSpawn(raw)
				if err != nil {
					return contract.ToolResult{}, err
				}
				result, err := e.launchChild(ctx, contract.ID("session"), opts.role, task, call.ID, 1, opts.options)
				if err != nil {
					return contract.ToolResult{}, err
				}
				names = append(names, result.Text)
			}
			raw, _ := json.Marshal(map[string]any{"agents": names, "count": len(names)})
			return contract.ToolResult{Text: string(raw)}, nil
		})
	}
	add("agent_resume", "恢复本会话已经创建的子Agent，保留其历史。未知工具结果需先人工核对。", tool.Object(map[string]any{"id": tool.String(), "prompt": tool.String()}, "id", "prompt"), false, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
		if !canSpawn {
			return contract.ToolResult{}, fmt.Errorf("no agent roles available or explicit delegation depth reached")
		}
		var a struct{ ID, Prompt string }
		json.Unmarshal(call.Arguments, &a)
		c := e.findChild(a.ID)
		if c == nil {
			return contract.ToolResult{}, fmt.Errorf("agent is not a child of this session")
		}
		return e.launchChild(ctx, c.id, c.role, a.Prompt, call.ID, c.generation+1, childOptions{Name: c.name, Model: c.model, Tools: c.tools, Once: c.once})
	})
	add("agent_wait", "等待本会话的子Agent并返回结果；超时只返回 still running，不取消。", tool.Object(map[string]any{"id": tool.String(), "timeout_seconds": map[string]any{"type": "integer"}}, "id"), true, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
		var a struct {
			ID      string
			Timeout int `json:"timeout_seconds"`
		}
		json.Unmarshal(call.Arguments, &a)
		return e.waitChild(ctx, a.ID, a.Timeout)
	})
	add("agent_wait_any", "等待任一未交付的子 Agent 完成并返回其结果（用于 Planner 在 Worker 完成时立即推进下一批）；超时返回 still running。", tool.Object(map[string]any{"timeout_seconds": map[string]any{"type": "integer"}}), true, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
		var a struct {
			Timeout int `json:"timeout_seconds"`
		}
		json.Unmarshal(call.Arguments, &a)
		return e.waitAnyChild(ctx, a.Timeout)
	})
	add("agent_answer", "立即读取子Agent的最新状态与结果，不等待。", tool.Object(map[string]any{"id": tool.String()}, "id"), true, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
		var a struct{ ID string }
		json.Unmarshal(call.Arguments, &a)
		c := e.findChild(a.ID)
		if c == nil {
			return contract.ToolResult{}, fmt.Errorf("unknown child agent")
		}
		raw, _ := json.Marshal(e.childView(c))
		return contract.ToolResult{Text: string(raw)}, nil
	})
	add("agent_stop", "取消指定子Agent并保留产物；archive=true 同时归档。", tool.Object(map[string]any{"id": tool.String(), "archive": map[string]any{"type": "boolean"}}, "id"), false, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
		var a struct {
			ID      string
			Archive bool
		}
		json.Unmarshal(call.Arguments, &a)
		c := e.findChild(a.ID)
		if c == nil {
			return contract.ToolResult{}, fmt.Errorf("unknown child agent")
		}
		c.cancel()
		if a.Archive {
			c.mu.Lock()
			c.archived = true
			c.mu.Unlock()
		}
		return contract.ToolResult{Text: "stop requested"}, nil
	})
	add("agent_send", "将补充信息持久投递给子Agent，在完整工具批次后消费；wait=true 时等待其下一次完成。", tool.Object(map[string]any{"id": tool.String(), "message": tool.String(), "wait": map[string]any{"type": "boolean"}}, "id", "message"), false, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
		var a struct {
			ID      string
			Message string
			Wait    bool
		}
		json.Unmarshal(call.Arguments, &a)
		c := e.findChild(a.ID)
		if c == nil {
			return contract.ToolResult{}, fmt.Errorf("unknown child agent")
		}
		select {
		case <-c.done:
			return contract.ToolResult{}, fmt.Errorf("agent finished; use agent_resume")
		default:
		}
		db, err := storage.Open(e.spec.Database)
		if err != nil {
			return contract.ToolResult{}, err
		}
		defer db.Close()
		if err = db.Enqueue(call.ID, c.id, a.Message); err != nil {
			return contract.ToolResult{}, err
		}
		if a.Wait {
			return e.waitChild(ctx, c.id, 0)
		}
		return contract.ToolResult{Text: "message queued"}, nil
	})
	add("agent_list", "列出本会话创建的子Agent：名称、角色、模型、工具、状态、归档。", tool.Object(map[string]any{"archived": map[string]any{"type": "boolean"}}), true, true, func(ctx context.Context, call contract.Call) (contract.ToolResult, error) {
		var a struct {
			Archived bool `json:"archived"`
		}
		json.Unmarshal(call.Arguments, &a)
		e.team.mu.Lock()
		list := make([]map[string]any, 0, len(e.team.children))
		for _, c := range e.team.children {
			if c.parent != e.state.ID {
				continue
			}
			c.mu.Lock()
			archived := c.archived
			c.mu.Unlock()
			if a.Archived != archived {
				continue
			}
			list = append(list, e.childView(c))
		}
		e.team.mu.Unlock()
		sort.Slice(list, func(i, j int) bool { return fmt.Sprint(list[i]["id"]) < fmt.Sprint(list[j]["id"]) })
		raw, _ := json.Marshal(list)
		return contract.ToolResult{Text: string(raw)}, nil
	})
}

type spawnOptions struct {
	role    string
	options childOptions
}

func parseSpawn(raw json.RawMessage) (spawnOptions, string, error) {
	var a struct {
		Name         string          `json:"name"`
		Role         string          `json:"role"`
		Task         string          `json:"task"`
		Prompt       string          `json:"prompt"`
		Instructions string          `json:"instructions"`
		Context      string          `json:"context"`
		Model        string          `json:"model"`
		Tools        []string        `json:"tools"`
		MaxSteps     int             `json:"max_steps"`
		Wait         bool            `json:"wait"`
		Once         bool            `json:"once"`
		Schema       json.RawMessage `json:"schema"`
		Budget       struct {
			Tokens int64 `json:"tokens"`
		} `json:"budget"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return spawnOptions{}, "", err
	}
	task := strings.TrimSpace(a.Task)
	if task == "" {
		task = strings.TrimSpace(a.Prompt)
	}
	if task == "" {
		return spawnOptions{}, "", fmt.Errorf("spawn 需要 task")
	}
	if len(task) > 32<<10 {
		return spawnOptions{}, "", fmt.Errorf("spawn task 超过 32 KiB")
	}
	if a.Context != "" && a.Context != "fresh" && a.Context != "fork" {
		return spawnOptions{}, "", fmt.Errorf("context 只接受 fresh 或 fork")
	}
	if len(a.Schema) > 0 && string(a.Schema) != "null" {
		var schema map[string]any
		if err := json.Unmarshal(a.Schema, &schema); err != nil {
			return spawnOptions{}, "", fmt.Errorf("schema 必须是 JSON 对象")
		}
	}
	return spawnOptions{role: strings.TrimSpace(a.Role), options: childOptions{
		Name: a.Name, Instructions: a.Instructions, Model: a.Model, Context: a.Context,
		Tools: a.Tools, Schema: a.Schema, Wait: a.Wait, Once: a.Once, MaxSteps: a.MaxSteps,
		BudgetTokens: a.Budget.Tokens,
	}}, task, nil
}

func (e *engine) findChild(idOrName string) *child {
	e.team.mu.Lock()
	defer e.team.mu.Unlock()
	if c := e.team.children[idOrName]; c != nil && c.parent == e.state.ID {
		return c
	}
	for _, c := range e.team.children {
		if c.parent == e.state.ID && c.name == idOrName {
			return c
		}
	}
	return nil
}

func (e *engine) waitChild(ctx context.Context, idOrName string, timeoutSeconds int) (contract.ToolResult, error) {
	c := e.findChild(idOrName)
	if c == nil {
		return contract.ToolResult{}, fmt.Errorf("unknown child agent")
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 300
	}
	timeout := time.Duration(min(timeoutSeconds, 600)) * time.Second
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return contract.ToolResult{}, ctx.Err()
	case <-timer.C:
		return contract.ToolResult{Text: "still running"}, nil
	case <-c.done:
		e.team.mu.Lock()
		c.delivered.Store(true)
		e.state.Delivered[c.id] = c.generation
		e.team.mu.Unlock()
		if c.err != nil {
			return contract.ToolResult{Text: c.result + "\n" + c.err.Error(), Error: true}, nil
		}
		return contract.ToolResult{Text: c.result}, nil
	}
}

// waitAnyChild mirrors the planner wake-up on the first finished worker in an
// event-driven planner/worker loop: it returns as soon as any undelivered child
// finishes instead of waiting for the whole batch.
func (e *engine) waitAnyChild(ctx context.Context, timeoutSeconds int) (contract.ToolResult, error) {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 300
	}
	timeout := time.Duration(min(timeoutSeconds, 600)) * time.Second
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		e.team.mu.Lock()
		children := make([]*child, 0, len(e.team.children))
		for _, c := range e.team.children {
			if c.parent == e.state.ID && !c.delivered.Load() {
				children = append(children, c)
			}
		}
		e.team.mu.Unlock()
		if len(children) == 0 {
			return contract.ToolResult{Text: "no active child agents"}, nil
		}
		for _, c := range children {
			select {
			case <-c.done:
				if !c.delivered.CompareAndSwap(false, true) {
					continue
				}
				e.team.mu.Lock()
				e.state.Delivered[c.id] = c.generation
				e.team.mu.Unlock()
				raw, _ := json.Marshal(e.childView(c))
				status := "completed"
				if c.err != nil {
					status = "failed"
				}
				return contract.ToolResult{Text: string(raw), Error: status == "failed"}, nil
			default:
			}
		}
		select {
		case <-ctx.Done():
			return contract.ToolResult{}, ctx.Err()
		case <-timer.C:
			return contract.ToolResult{Text: "still running"}, nil
		case <-ticker.C:
		}
	}
}

func (e *engine) childView(c *child) map[string]any {
	c.mu.Lock()
	archived, reply, finishedAt := c.archived, string(c.reply), c.finishedAt
	result, childErr := c.result, c.err
	c.mu.Unlock()
	status := "running"
	select {
	case <-c.done:
		status = "completed"
		if childErr != nil {
			status = "failed"
		}
	default:
	}
	view := map[string]any{
		"id": c.id, "name": c.name, "role": c.role, "model": c.model, "tools": c.tools,
		"status": status, "archived": archived, "once": c.once, "wait": c.wait,
	}
	if reply != "" {
		view["result"] = json.RawMessage(reply)
	} else if result != "" {
		view["text"] = result
	}
	if childErr != nil {
		view["error"] = childErr.Error()
	}
	if !c.startedAt.IsZero() {
		view["started_at"] = c.startedAt.Format(time.RFC3339)
	}
	if !finishedAt.IsZero() {
		view["finished_at"] = finishedAt.Format(time.RFC3339)
	}
	return view
}

func activeChildCount(children map[string]*child) int {
	n := 0
	for _, c := range children {
		select {
		case <-c.done:
		default:
			n++
		}
	}
	return n
}
