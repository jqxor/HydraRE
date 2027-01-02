package ompagent

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"hydrare/internal/agent"
	"hydrare/internal/modelapi"
)

type resolvedProvider struct {
	BaseURL string
	Model   string
	Format  string
	Auth    string
	Token   string
}

func resolveProvider(spec agent.Spec) (resolvedProvider, error) {
	p := resolvedProvider{
		BaseURL: strings.TrimRight(strings.TrimSpace(spec.ProviderBaseURL), "/"),
		Model:   strings.TrimSpace(spec.Model),
		Format:  strings.TrimSpace(spec.ProviderAPIFormat),
		Auth:    strings.TrimSpace(spec.ProviderAuthMode),
		Token:   strings.TrimSpace(spec.ProviderToken),
	}
	if p.BaseURL == "" || p.Model == "" || p.Token == "" {
		raw, err := os.ReadFile(filepath.Join(spec.Workspace, "runtime-credentials.json"))
		if err == nil {
			var file struct {
				Provider struct {
					BaseURL   string `json:"base_url"`
					Model     string `json:"model"`
					APIFormat string `json:"api_format"`
					AuthMode  string `json:"auth_mode"`
					APIKey    string `json:"api_key"`
				} `json:"provider"`
			}
			if json.Unmarshal(raw, &file) == nil {
				if p.BaseURL == "" {
					p.BaseURL = strings.TrimRight(strings.TrimSpace(file.Provider.BaseURL), "/")
				}
				if p.Model == "" {
					p.Model = strings.TrimSpace(file.Provider.Model)
				}
				if p.Format == "" {
					p.Format = strings.TrimSpace(file.Provider.APIFormat)
				}
				if p.Auth == "" {
					p.Auth = strings.TrimSpace(file.Provider.AuthMode)
				}
				if p.Token == "" {
					p.Token = strings.TrimSpace(file.Provider.APIKey)
				}
			}
		}
	}
	if p.BaseURL == "" || p.Model == "" {
		return p, fmt.Errorf("omp 内核缺少模型 Provider 配置（base_url/model）")
	}
	return p, nil
}

// probeProviderEndpoint fails a dead loopback model endpoint before OMP starts.
// OMP's transport retries connection failures six times with growing backoff,
// which would otherwise keep HydraRe and its tests waiting more than 30s for a
// local service that is plainly not listening.
func probeProviderEndpoint(p resolvedProvider) error {
	u, err := url.Parse(p.BaseURL)
	if err != nil {
		return nil
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "::1" && !strings.EqualFold(host, "localhost") {
		return nil
	}
	port := u.Port()
	if port == "" {
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 300*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return nil
	}
	apiErr := &modelapi.APIError{
		Phase: "transport", Code: "endpoint_unreachable",
		Message: "模型服务不可达（" + u.Host + "）", Retryable: false,
	}
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		apiErr.Code, apiErr.Message, apiErr.Retryable = "request_timeout", "等待模型服务响应超时（"+u.Host+"）", true
	}
	return apiErr
}

func ompAPIFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "anthropic", "anthropic_messages", "anthropic-messages":
		return "anthropic-messages"
	case "responses", "openai-responses":
		return "openai-responses"
	case "chat", "chat_completions", "chat-completions", "openai-completions":
		return "openai-completions"
	default:
		return "openai-completions"
	}
}

func ompBearerAuth(auth, api string) bool {
	switch strings.ToLower(strings.TrimSpace(auth)) {
	case "bearer":
		return true
	case "x-api-key":
		return false
	case "", "auto":
		return api != "anthropic-messages"
	default:
		return api != "anthropic-messages"
	}
}

func yamlQuote(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(value) + `"`
}

func writeOMPConfig(agentDir string, provider resolvedProvider, contextWindow, maxTokens int) error {
	if err := os.MkdirAll(agentDir, 0700); err != nil {
		return err
	}
	api := ompAPIFormat(provider.Format)
	if contextWindow <= 0 {
		contextWindow = 128000
	}
	if maxTokens <= 0 {
		maxTokens = 8192
	}
	var b strings.Builder
	b.WriteString("providers:\n")
	b.WriteString("  hydrare:\n")
	fmt.Fprintf(&b, "    baseUrl: %s\n", yamlQuote(provider.BaseURL))
	fmt.Fprintf(&b, "    api: %s\n", yamlQuote(api))
	b.WriteString("    apiKey: \"HYDRARE_OMP_API_KEY\"\n")
	if ompBearerAuth(provider.Auth, api) {
		b.WriteString("    authHeader: true\n")
	}
	b.WriteString("    disableStrictTools: true\n")
	if api == "openai-completions" {
		// Skip OMP's live thinking-format probing on custom gateways. The
		// provider configuration already determines the request dialect.
		b.WriteString("    compat:\n")
		b.WriteString("      thinkingFormat: \"openai\"\n")
		b.WriteString("      reasoningDisableMode: \"omit\"\n")
	}
	b.WriteString("    models:\n")
	fmt.Fprintf(&b, "      - id: %s\n", yamlQuote(provider.Model))
	fmt.Fprintf(&b, "        name: %s\n", yamlQuote(provider.Model))
	fmt.Fprintf(&b, "        contextWindow: %d\n", contextWindow)
	fmt.Fprintf(&b, "        maxTokens: %d\n", maxTokens)
	if err := os.WriteFile(filepath.Join(agentDir, "models.yml"), []byte(b.String()), 0600); err != nil {
		return err
	}
	// HydraRe owns task retries and model-blocked handling. Leaving OMP's
	// built-in retry loop on can hold a task behind its 10-attempt exponential
	// backoff (up to five minutes per wait) after the provider is already gone.
	config := fmt.Sprintf("modelRoles:\n  default: %s\nretry:\n  enabled: false\n  maxRetries: 0\n  modelFallback: false\n", yamlQuote("hydrare/"+provider.Model))
	return os.WriteFile(filepath.Join(agentDir, "config.yml"), []byte(config), 0600)
}

func sessionUUID(threadID string) string {
	sum := sha256.Sum256([]byte("hydrare-omp-session:" + threadID))
	sum[6] = (sum[6] & 0x0f) | 0x50
	sum[8] = (sum[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s", hex.EncodeToString(sum[0:4]), hex.EncodeToString(sum[4:6]), hex.EncodeToString(sum[6:8]), hex.EncodeToString(sum[8:10]), hex.EncodeToString(sum[10:16]))
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

func newThreadID() string {
	return "session_" + randomHex(16)
}

func envMap(values []string) map[string]string {
	out := map[string]string{}
	for _, item := range values {
		key, value, ok := strings.Cut(item, "=")
		if !ok || key == "" {
			continue
		}
		out[key] = value
	}
	return out
}

func mcpConfig(servers []agent.MCPServer, executable string) map[string]any {
	out := map[string]any{}
	for _, server := range servers {
		id := strings.TrimSpace(server.ID)
		if id == "" {
			continue
		}
		switch server.Transport {
		case "inprocess":
			env := envMap(server.Env)
			env["HYDRARE_INTEL_URL"] = server.URL
			env["HYDRARE_INTEL_TOKEN"] = server.Token
			out[id] = map[string]any{
				"type":    "stdio",
				"command": executable,
				"args":    []string{"mcp-intel"},
				"env":     env,
			}
		case "stdio", "":
			env := envMap(server.Env)
			out[id] = map[string]any{
				"type":    "stdio",
				"command": server.Command,
				"args":    server.Args,
				"env":     env,
			}
		case "http", "streamable_http", "sse":
			entry := map[string]any{"url": server.URL}
			if server.Transport == "sse" {
				entry["type"] = "sse"
			} else {
				entry["type"] = "http"
			}
			if strings.TrimSpace(server.Token) != "" {
				entry["headers"] = map[string]string{"Authorization": "Bearer " + server.Token}
			}
			out[id] = entry
		}
	}
	return out
}

func writeMCPConfig(workspace string, servers []agent.MCPServer, executable string, lazy bool) error {
	if lazy {
		// External servers are exposed through hydrare_intel's lazy gateway.
		// Keep only the in-process host server so OMP does not start Docker
		// containers or load every external tool schema at session startup.
		filtered := make([]agent.MCPServer, 0, 1)
		for _, server := range servers {
			if server.Transport == "inprocess" {
				filtered = append(filtered, server)
			}
		}
		if len(filtered) > 0 {
			servers = filtered
		}
	}
	dir := filepath.Join(workspace, ".omp")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(map[string]any{"mcpServers": mcpConfig(servers, executable)}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "mcp.json"), raw, 0600)
}

func writeGuardExtension(agentDir string) (string, error) {
	if err := os.MkdirAll(agentDir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(agentDir, "hydrare-guard.js")
	const source = `export default function hydrareGuard(pi) {
  pi.on("tool_call", async (event) => {
    const url = process.env.HYDRARE_OMP_GUARD_URL;
    if (!url) return;
    try {
      const res = await fetch(url, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": "Bearer " + (process.env.HYDRARE_OMP_GUARD_TOKEN || ""),
        },
        body: JSON.stringify({ toolName: event.toolName, input: event.input, toolCallId: event.toolCallId }),
      });
      if (!res.ok) return { block: true, reason: "HydraRe guard HTTP " + res.status };
      const data = await res.json();
      if (data && data.allow === false) {
        return { block: true, reason: data.reason || "blocked by HydraRe guard" };
      }
    } catch (err) {
      return { block: true, reason: "HydraRe guard unavailable: " + String(err) };
    }
  });
}
`
	return path, os.WriteFile(path, []byte(source), 0600)
}

const ompKernelNote = `
## OMP 执行内核（HydraRe 宿主）
当前任务由 Oh My Pi（omp）内核执行。请使用当前可见的 omp 工具完成工作；工具列表以 omp 实际提供为准。
- AGENTS.md、任务策略和角色正文里的旧内核工具名只是历史规则说明，不是可调用工具：
  - agent_spawn / agent_spawn_batch → task（批量用 task 的 tasks 参数；按任务简报选择 agent）
  - agent_wait / agent_wait_any / agent_list / agent_answer → 直接等待 task 返回或使用 wait；不要调用不存在的 agent_* 工具
  - agent_send / agent_stop → 不再提供；不要调用旧名，按 task / wait 返回结果收敛
  - workspace_read / workspace_write → read / write / edit（grep、glob 辅助检索）；skill_read → 按需加载技能，不要预加载全部技能
  - HydraRe 宿主 MCP 工具的真实名称是 mcp__hydrare_intel_<tool> 或命名空间命令 mcp-hydrare_intel <tool> -j '<json>'；以工具目录里的实际名称为准
- 运行环境已由宿主在启动时探测并准备：开始任何分析前先读 AGENTS.md 的“运行环境”段与 .agents/skills/runtime-environment/SKILL.md（以及 task-context.json）；其中已给出 OS、Shell 后端、工作区、已探测工具版本与路径、样本与设备状态。除非工具实际报错、版本不匹配或切换设备，否则不要再运行 pwd/ls/which/where/--version/adb get-state/getprop 等命令探索环境。设备状态以当前 task-context.json 与最新 device_status 刷新结果为准，不沿用旧轮次“设备离线/未就绪”结论。
- Skills 不随启动全量扫描或列出：按需用 mcp-hydrare_intel skill_load -j '{"id":"<skill-id>","reason":"..."}'（或 read .agents/skills/<id>/SKILL.md）加载当前需要的单个技能，不要一次性读取全部 Skill。
- 外部 MCP（Docker/pentest/jadx/rea/ctf 等）默认懒加载，不随会话启动：先 mcp-hydrare_intel mcp_list，再用 mcp-hydrare_intel mcp_tools -j '{"server":"<id>","query":"<关键词>"}'（首次会启动对应服务）或直接 mcp-hydrare_intel mcp_call -j '{"server":"<id>","tool":"<tool>","arguments":{...}}'；不要一次启动或查询全部 MCP。
- Shell 命令使用 bash；子 Agent 使用 task / wait。当前任务角色已注册为 omp 项目 Agent，在 task 中按角色 ID 选用。
- 需要返回结果 JSON 时直接输出完整 JSON 文本；不要用 reply 或 yield 工具代替宿主回复。
`

func validAgentID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for i, ch := range value {
		if ch >= 'a' && ch <= 'z' || ch == '-' || ch == '_' || i > 0 && ch >= '0' && ch <= '9' {
			continue
		}
		return false
	}
	return true
}

// writeRoleAgents publishes HydraRe's enabled runtime roles as OMP project
// agents under .omp/agents, so OMP's task tool can delegate to the same role
// IDs the task instructions name (for example ctf-pwn and server-feature-test).
func writeRoleAgents(workspace string, roles []agent.Role) ([]string, error) {
	if len(roles) == 0 {
		return nil, nil
	}
	dir := filepath.Join(workspace, ".omp", "agents")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	ids := []string{}
	for _, role := range roles {
		id := strings.TrimSpace(role.ID)
		if !validAgentID(id) {
			continue
		}
		name := strings.TrimSpace(role.Name)
		if name == "" {
			name = id
		}
		body := strings.TrimSpace(role.Instructions)
		if body == "" {
			body = "你是 HydraRe 的 " + name + " 子 Agent，按父 Agent 的任务简报执行并返回事实与证据。"
		}
		body += "\n\n" + strings.TrimSpace(ompKernelNote)
		content := fmt.Sprintf("---\nname: %s\ndescription: %s\nspawns: %s\n---\n\n%s\n",
			yamlQuote(id), yamlQuote(name), yamlQuote("*"), body)
		if err := os.WriteFile(filepath.Join(dir, id+".md"), []byte(content), 0600); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}

func writeSystemAppend(agentDir, workspace, system string, roles []agent.Role, forceSystem bool) (string, error) {
	if err := os.MkdirAll(agentDir, 0700); err != nil {
		return "", err
	}
	roleIDs, err := writeRoleAgents(workspace, roles)
	if err != nil {
		return "", err
	}
	appendText := ""
	trimmedSystem := strings.TrimSpace(system)
	if trimmedSystem != "" {
		existing, _ := os.ReadFile(filepath.Join(workspace, "AGENTS.md"))
		existingText := strings.TrimSpace(string(existing))
		// OMP loads AGENTS.md as a context file for normal sessions. Only
		// append the system prompt when it is not already that context (or
		// when context files are disabled for a no-tools auxiliary run);
		// otherwise the entire instruction file would be sent twice every turn.
		if forceSystem || existingText == "" || existingText != trimmedSystem && !strings.Contains(existingText, trimmedSystem) {
			appendText = system
		}
	}
	appendText += ompKernelNote
	if len(roleIDs) > 0 {
		appendText += "\n本任务可用的 omp 子 Agent 角色 ID：" + strings.Join(roleIDs, "、") + "。\n"
	}
	path := filepath.Join(agentDir, "system-append.md")
	return path, os.WriteFile(path, []byte(appendText), 0600)
}

func hostEnvValue(key string) string {
	for _, item := range os.Environ() {
		name, value, ok := strings.Cut(item, "=")
		if ok && strings.EqualFold(name, key) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// hostProviderProxy mirrors the Go model client: an explicit proxy in the
// HydraRe process environment routes model calls, but Windows' registry
// system proxy does not. OMP/Bun honors the Windows system proxy by default
// and would tunnel provider calls through a proxy Go never used.
func hostProviderProxy(baseURL string) string {
	parsed, _ := url.Parse(baseURL)
	keys := []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"}
	if parsed == nil || !strings.EqualFold(parsed.Scheme, "https") {
		keys = []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"}
	}
	for _, key := range keys {
		if value := hostEnvValue(key); value != "" {
			return value
		}
	}
	return ""
}

func providerNoProxy(base string, provider resolvedProvider) string {
	host := ""
	if parsed, err := url.Parse(provider.BaseURL); err == nil {
		host = strings.TrimSpace(parsed.Hostname())
	}
	seen := map[string]bool{}
	rules := []string{}
	add := func(rule string) {
		rule = strings.TrimSpace(rule)
		if rule == "" {
			return
		}
		key := strings.ToLower(rule)
		if seen[key] {
			return
		}
		seen[key] = true
		rules = append(rules, rule)
	}
	for _, rule := range strings.FieldsFunc(base, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' }) {
		add(rule)
	}
	// The HydraRe guard extension and local MCP bridges call loopback HTTP
	// servers while a task capture proxy is installed in HTTP_PROXY; loopback
	// must always bypass it.
	for _, local := range []string{"localhost", "127.0.0.1", "::1", "[::1]"} {
		add(local)
	}
	if host != "" {
		add(host)
	}
	return strings.Join(rules, ",")
}

func providerEnvKeys() []string {
	keys := []string{
		"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY",
		"DEEPSEEK_API_KEY", "OPENROUTER_API_KEY", "GROQ_API_KEY", "XAI_API_KEY",
		"MISTRAL_API_KEY", "TOGETHER_API_KEY", "FIREWORKS_API_KEY", "CEREBRAS_API_KEY",
		"STENCIL_API_KEY", "COMMAND_CODE_API_KEY", "SILICONFLOW_API_KEY", "ZAI_API_KEY",
	}
	sort.Strings(keys)
	return keys
}
