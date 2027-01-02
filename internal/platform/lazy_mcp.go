package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"hydrare/internal/agent"
	"hydrare/internal/mcp"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// lazyMCPPool keeps external MCP servers cold until an agent explicitly asks
// for their tools. OMP normally starts every configured MCP server when a
// session is created, which on HydraRe means several Docker containers per
// module plus their complete tool schemas in every model turn. The gateway
// tools (mcp_list / mcp_tools / mcp_call) instead start only the requested
// server and reuse that connection for the rest of the run.
type lazyMCPPool struct {
	mu        sync.Mutex
	ctx       context.Context
	workspace string
	order     []string
	servers   map[string]*lazyMCPServerState
	closed    bool
}

type lazyMCPServerState struct {
	mu          sync.Mutex
	id          string
	name        string
	server      agent.MCPServer
	client      *mcp.Client
	ready       bool
	toolsLoaded bool
	tools       []lazyMCPTool
}

type lazyMCPTool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	InputSchema any    `json:"inputSchema,omitempty"`
}

func newLazyMCPPool(ctx context.Context, workspace string, servers []agent.MCPServer) *lazyMCPPool {
	if ctx == nil {
		ctx = context.Background()
	}
	pool := &lazyMCPPool{ctx: ctx, workspace: workspace, servers: map[string]*lazyMCPServerState{}}
	for _, server := range servers {
		id := strings.TrimSpace(server.ID)
		if id == "" || server.Transport == "inprocess" || id == reservedIntelMCPID {
			continue
		}
		if _, exists := pool.servers[id]; exists {
			continue
		}
		name := strings.TrimSpace(server.Name)
		if name == "" {
			name = id
		}
		pool.servers[id] = &lazyMCPServerState{id: id, name: name, server: server}
		pool.order = append(pool.order, id)
	}
	sort.Strings(pool.order)
	return pool
}

func (p *lazyMCPPool) Close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	states := make([]*lazyMCPServerState, 0, len(p.servers))
	for _, state := range p.servers {
		states = append(states, state)
	}
	p.mu.Unlock()
	for _, state := range states {
		state.mu.Lock()
		if state.client != nil {
			state.client.Close()
			state.client = nil
		}
		state.ready, state.toolsLoaded, state.tools = false, false, nil
		state.mu.Unlock()
	}
}

func (p *lazyMCPPool) List() []map[string]any {
	if p == nil {
		return []map[string]any{}
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return []map[string]any{}
	}
	states := make([]*lazyMCPServerState, 0, len(p.order))
	for _, id := range p.order {
		if state := p.servers[id]; state != nil {
			states = append(states, state)
		}
	}
	p.mu.Unlock()
	out := make([]map[string]any, 0, len(states))
	for _, state := range states {
		state.mu.Lock()
		status := "cold"
		if state.ready && state.client != nil {
			status = "ready"
		}
		entry := map[string]any{
			"id": state.id, "name": state.name, "transport": state.server.Transport, "status": status,
			"usage": "mcp_tools({server, query?}) 查看工具；mcp_call({server, tool, arguments}) 按需启动并调用",
		}
		if state.toolsLoaded {
			entry["tools"] = len(state.tools)
		}
		state.mu.Unlock()
		out = append(out, entry)
	}
	return out
}

func (p *lazyMCPPool) state(id string) (*lazyMCPServerState, error) {
	if p == nil {
		return nil, fmt.Errorf("当前任务没有可用的懒加载 MCP 服务")
	}
	p.mu.Lock()
	closed := p.closed
	state := p.servers[strings.TrimSpace(id)]
	p.mu.Unlock()
	if closed {
		return nil, fmt.Errorf("任务已结束，MCP 连接已关闭")
	}
	if state == nil {
		ids := []string{}
		if p != nil {
			p.mu.Lock()
			ids = append(ids, p.order...)
			p.mu.Unlock()
		}
		if len(ids) == 0 {
			return nil, fmt.Errorf("未配置外部 MCP 服务")
		}
		return nil, fmt.Errorf("未知 MCP 服务 %q；可用服务：%s", id, strings.Join(ids, ", "))
	}
	return state, nil
}

func (state *lazyMCPServerState) closeLocked() {
	if state.client != nil {
		state.client.Close()
		state.client = nil
	}
	state.ready, state.toolsLoaded, state.tools = false, false, nil
}

func (p *lazyMCPPool) connect(state *lazyMCPServerState, ctx context.Context) error {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return fmt.Errorf("任务已结束，MCP 连接已关闭")
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.ready && state.client != nil {
		return nil
	}
	if err := p.ctx.Err(); err != nil {
		return fmt.Errorf("任务已结束：%w", err)
	}
	server := state.server
	var client *mcp.Client
	var err error
	switch server.Transport {
	case "stdio", "":
		if strings.TrimSpace(server.Command) == "" {
			return fmt.Errorf("MCP %s 缺少 stdio 命令", server.ID)
		}
		client, err = mcp.Stdio(p.ctx, server.Command, server.Args, server.Env, p.workspace)
	case "http", "streamable_http", "sse":
		if strings.TrimSpace(server.URL) == "" {
			return fmt.Errorf("MCP %s 缺少 URL", server.ID)
		}
		client = mcp.HTTP(server.URL, server.Token)
	default:
		return fmt.Errorf("不支持的 MCP 传输方式 %q", server.Transport)
	}
	if err != nil {
		return fmt.Errorf("MCP %s 启动失败：%w", server.ID, err)
	}
	wait := 90 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		if left := time.Until(deadline); left < wait {
			wait = left
		}
	}
	if wait <= 0 {
		wait = time.Second
	}
	initCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if err = client.Init(initCtx); err != nil {
		client.Close()
		return fmt.Errorf("MCP %s 初始化失败：%w", server.ID, err)
	}
	state.client, state.ready = client, true
	state.toolsLoaded, state.tools = false, nil
	return nil
}

func (p *lazyMCPPool) loadTools(state *lazyMCPServerState, ctx context.Context) error {
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.toolsLoaded {
		return nil
	}
	if !state.ready || state.client == nil {
		return fmt.Errorf("MCP 会话尚未连接")
	}
	tools := []lazyMCPTool{}
	cursor := ""
	seen := map[string]bool{"": true}
	names := map[string]bool{}
	for {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		listCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		raw, err := state.client.Call(listCtx, "tools/list", params)
		cancel()
		if err != nil {
			return fmt.Errorf("MCP %s 列出工具失败：%w", state.id, err)
		}
		var list struct {
			Tools []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				InputSchema any    `json:"inputSchema"`
			} `json:"tools"`
			NextCursor string `json:"nextCursor"`
		}
		if err = json.Unmarshal(raw, &list); err != nil {
			return fmt.Errorf("MCP %s 工具列表无效：%w", state.id, err)
		}
		for _, tool := range list.Tools {
			name := strings.TrimSpace(tool.Name)
			if name == "" || names[name] {
				continue
			}
			names[name] = true
			description := strings.TrimSpace(tool.Description)
			if len([]rune(description)) > 600 {
				description = string([]rune(description)[:600]) + "…"
			}
			tools = append(tools, lazyMCPTool{Name: name, Description: description, InputSchema: tool.InputSchema})
		}
		if list.NextCursor == "" || seen[list.NextCursor] {
			break
		}
		seen[list.NextCursor] = true
		cursor = list.NextCursor
	}
	state.tools = tools
	state.toolsLoaded = true
	return nil
}

func (p *lazyMCPPool) Tools(ctx context.Context, serverID, query, exactTool string, withSchema bool) (map[string]any, error) {
	state, err := p.state(serverID)
	if err != nil {
		return nil, err
	}
	if err = p.connect(state, ctx); err != nil {
		return nil, err
	}
	state.mu.Lock()
	if !state.toolsLoaded {
		state.mu.Unlock()
		if err = p.loadTools(state, ctx); err != nil {
			return nil, err
		}
		state.mu.Lock()
	}
	tools := append([]lazyMCPTool(nil), state.tools...)
	name := state.name
	state.mu.Unlock()
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	filtered := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		if exactTool != "" && tool.Name != exactTool {
			continue
		}
		if exactTool == "" && len(terms) > 0 {
			haystack := strings.ToLower(tool.Name + " " + tool.Description)
			matched := true
			for _, term := range terms {
				if !strings.Contains(haystack, term) {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
		}
		entry := map[string]any{"name": tool.Name, "description": tool.Description}
		if withSchema || exactTool != "" {
			entry["inputSchema"] = tool.InputSchema
		}
		filtered = append(filtered, entry)
	}
	return map[string]any{
		"server": serverID, "name": name, "total": len(tools), "returned": len(filtered),
		"tools": filtered,
		"note":  "默认只返回工具名和摘要；需要参数结构时传 tool=工具名 或 schema=true。调用用 mcp_call({server,tool,arguments})。",
	}, nil
}

func (p *lazyMCPPool) Call(ctx context.Context, serverID, tool string, arguments json.RawMessage) (map[string]any, error) {
	state, err := p.state(serverID)
	if err != nil {
		return nil, err
	}
	tool = strings.TrimSpace(tool)
	if tool == "" {
		return nil, fmt.Errorf("tool 不能为空")
	}
	args := []byte("{}")
	if trimmed := strings.TrimSpace(string(arguments)); trimmed != "" && trimmed != "null" {
		args = []byte(trimmed)
	}
	var parsed map[string]any
	if err = json.Unmarshal(args, &parsed); err != nil {
		return nil, fmt.Errorf("arguments 必须是 JSON 对象：%w", err)
	}
	if err = p.connect(state, ctx); err != nil {
		return nil, err
	}
	state.mu.Lock()
	client := state.client
	state.mu.Unlock()
	if client == nil {
		return nil, fmt.Errorf("MCP %s 未连接", serverID)
	}
	raw, callErr := client.Call(ctx, "tools/call", map[string]any{"name": tool, "arguments": parsed})
	if callErr != nil {
		// Drop the broken connection so a later call can reconnect cleanly.
		state.mu.Lock()
		state.closeLocked()
		state.mu.Unlock()
		return nil, fmt.Errorf("MCP %s / %s 调用失败：%w", serverID, tool, callErr)
	}
	var result map[string]any
	if err = json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("MCP %s / %s 返回无效结果：%w", serverID, tool, err)
	}
	return result, nil
}

func (rt *RuntimeIntegration) registerLazyMCPRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/internal/mcp/list", rt.handleLazyMCPList)
	mux.HandleFunc("POST /api/internal/mcp/tools", rt.handleLazyMCPTools)
	mux.HandleFunc("POST /api/internal/mcp/call", rt.handleLazyMCPCall)
}

func (rt *RuntimeIntegration) lazyMCP(w http.ResponseWriter, r *http.Request) (*intelSession, *lazyMCPPool, bool) {
	session := rt.requestIntelSession(w, r)
	if session == nil {
		return nil, nil, false
	}
	session.mu.Lock()
	pool := session.mcpPool
	session.mu.Unlock()
	if pool == nil {
		reply(w, 200, map[string]any{"error": "当前任务没有可用的懒加载 MCP 服务"})
		return nil, nil, false
	}
	return session, pool, true
}

func (rt *RuntimeIntegration) handleLazyMCPList(w http.ResponseWriter, r *http.Request) {
	if !emptyBody(w, r) {
		return
	}
	_, pool, ok := rt.lazyMCP(w, r)
	if !ok {
		return
	}
	reply(w, 200, map[string]any{"servers": pool.List(), "lazy": true})
}

func (rt *RuntimeIntegration) handleLazyMCPTools(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Server string `json:"server"`
		Query  string `json:"query"`
		Tool   string `json:"tool"`
		Schema bool   `json:"schema"`
	}
	if !jsonBody(w, r, &body) {
		return
	}
	_, pool, ok := rt.lazyMCP(w, r)
	if !ok {
		return
	}
	out, err := pool.Tools(r.Context(), body.Server, body.Query, body.Tool, body.Schema)
	if err != nil {
		reply(w, 502, map[string]string{"error": err.Error()})
		return
	}
	reply(w, 200, out)
}

func (rt *RuntimeIntegration) handleLazyMCPCall(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Server    string          `json:"server"`
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if !jsonBody(w, r, &body) {
		return
	}
	session, pool, ok := rt.lazyMCP(w, r)
	if !ok {
		return
	}
	start := time.Now()
	out, err := pool.Call(r.Context(), body.Server, body.Tool, body.Arguments)
	server, tool := strings.TrimSpace(body.Server), strings.TrimSpace(body.Tool)
	if server != "" && tool != "" {
		status, detail := "success", ""
		if err != nil {
			status, detail = "failure", truncateText(err.Error(), 500)
		}
		_ = rt.store.transaction(func(tx *sql.Tx) error {
			return insertToolUseTx(tx, toolUseRow{
				ID: id("tooluse"), OccurredNS: start.UnixNano(), Kind: "mcp",
				TargetID: tool, TargetName: tool, Server: server, Tool: tool,
				TaskID: session.taskID, ProjectID: session.projectID, TaskName: session.taskName,
				Module: session.module, RunID: session.runID, Status: status, Source: "mcp_call", Detail: detail,
			})
		})
	}
	if err != nil {
		reply(w, 502, map[string]string{"error": err.Error()})
		return
	}
	reply(w, 200, out)
}
