package ompagent

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"hydrare/internal/agent"
	"hydrare/internal/agent/contract"
	"hydrare/internal/localtime"
	"hydrare/internal/modelapi"
	"hydrare/internal/storage"
)

const (
	rpcReadyTimeout = 45 * time.Second
	shutdownTimeout = 8 * time.Second
)

// FindExecutable locates the Oh My Pi (omp) executable.
func FindExecutable() (string, error) {
	if value := strings.TrimSpace(os.Getenv("HYDRARE_OMP_BIN")); value != "" {
		if info, err := os.Stat(value); err == nil && !info.IsDir() {
			return value, nil
		}
		return "", fmt.Errorf("HYDRARE_OMP_BIN 指向的 omp 不存在：%s", value)
	}
	if path, err := exec.LookPath("omp"); err == nil {
		return path, nil
	}
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "omp.exe"),
			filepath.Join(dir, "omp", "omp.exe"),
			filepath.Join(dir, "omp"),
		)
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		candidates = append(candidates, filepath.Join(local, "omp", "omp.exe"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "omp.exe"),
			filepath.Join(home, ".local", "bin", "omp"),
			filepath.Join(home, ".omp", "bin", "omp"),
		)
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("未找到 omp（Oh My Pi）可执行文件；请安装 omp 并确保 omp 在 PATH 中，或设置 HYDRARE_OMP_BIN")
}

// Available reports whether an omp executable can be found.
func Available() bool {
	_, err := FindExecutable()
	return err == nil
}

type callbackGate struct {
	mu sync.Mutex
}

func (g *callbackGate) call(fn func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return fn()
}

type runner struct {
	spec       agent.Spec
	cb         agent.Callbacks
	bin        string
	workspace  string
	agentDir   string
	sessionDir string
	daemonDir  string
	threadID   string
	provider   resolvedProvider
	gate       callbackGate

	stateMu         sync.Mutex
	turnID          string
	turnCount       int
	toolCalls       map[string]toolCallInfo
	pending         map[string]toolCallInfo
	blockedTools    map[string]bool
	subagentSeen    map[string]bool
	subagentBriefed map[string]bool
	subagentDone    map[string]bool
	currentPhase    string
	guardURL        string
	guardToken      string
	guardListener   net.Listener
	guardServer     *http.Server
	guardCancel     context.CancelFunc
	modelDB         *storage.Runtime
}

type toolCallInfo struct {
	Name string
	Args json.RawMessage
}

// Run executes one prompt through Oh My Pi's RPC mode and adapts its events to
// HydraRe's agent callbacks.
func Run(ctx context.Context, spec agent.Spec, cb agent.Callbacks) (string, error) {
	bin, err := FindExecutable()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(spec.Workspace) == "" {
		return "", fmt.Errorf("omp 内核缺少任务工作区")
	}
	workspace := spec.Workspace
	home := spec.Home
	if strings.TrimSpace(home) == "" {
		home = filepath.Join(workspace, ".hydrare-agent")
	}
	provider, err := resolveProvider(spec)
	if err != nil {
		return "", err
	}
	threadID := strings.TrimSpace(spec.ThreadID)
	if threadID == "" {
		threadID = newThreadID()
	}
	if cb.Thread != nil {
		if err = cb.Thread(threadID); err != nil {
			return "", err
		}
	}
	phase := func(value string) {
		if cb.Phase != nil {
			_ = cb.Phase(threadID, value)
		}
	}
	phase("preparing")
	if err = probeProviderEndpoint(provider); err != nil {
		return "", err
	}
	agentDir := filepath.Join(home, "omp-agent")
	sessionDir := filepath.Join(home, "omp-sessions")
	isolatedHome := filepath.Join(home, "home")
	daemonDir := filepath.Join(isolatedHome, ".omp", "run", "daemon")
	for _, dir := range []string{agentDir, sessionDir, isolatedHome} {
		if err = os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
	}
	if err = writeOMPConfig(agentDir, provider, spec.ContextWindow, spec.MaxOutput); err != nil {
		return "", err
	}
	exe, exeErr := os.Executable()
	if exeErr != nil {
		exe = ""
	}
	if err = writeMCPConfig(workspace, spec.Servers, exe, spec.LazyMCP); err != nil {
		return "", err
	}
	appendPath, err := writeSystemAppend(agentDir, workspace, spec.System, spec.Roles, spec.NoTools)
	if err != nil {
		return "", err
	}

	r := &runner{
		spec: spec, cb: cb, bin: bin, workspace: workspace, agentDir: agentDir,
		sessionDir: sessionDir, daemonDir: daemonDir, threadID: threadID, provider: provider,
		toolCalls: map[string]toolCallInfo{}, pending: map[string]toolCallInfo{}, blockedTools: map[string]bool{},
		subagentSeen: map[string]bool{}, subagentBriefed: map[string]bool{}, subagentDone: map[string]bool{},
	}
	if strings.TrimSpace(spec.Database) != "" && strings.TrimSpace(spec.TaskID) != "" {
		if db, err := storage.Open(spec.Database); err == nil {
			r.modelDB = db
			defer db.Close()
		}
	}
	guardCallbacks := !spec.GuardDisabled && (cb.BeforeTool != nil || spec.RequireToolGuard)
	// Even with HydraRe's approval guard disabled, a task that opted out of
	// networking still needs the extension to refuse OMP's URL/web tools.
	guardEnabled := !spec.NoTools && (guardCallbacks || !spec.Network)
	extensionPath := ""
	if guardEnabled {
		if err = r.startGuardServer(ctx); err != nil {
			return "", err
		}
		defer r.closeGuardServer()
		extensionPath, err = writeGuardExtension(agentDir)
		if err != nil {
			return "", err
		}
	}

	args := []string{
		"--mode", "rpc",
		"--no-ui",
		"--cwd", workspace,
		"--session-dir", sessionDir,
		"--session-id", sessionUUID(threadID),
		"--model", "hydrare/" + provider.Model,
		"--approval-mode", "yolo",
		"--no-lsp",
		"--no-title",
		"--no-judge",
		"--no-spotlight",
		"--append-system-prompt", appendPath,
	}
	if spec.NoTools {
		args = append(args, "--no-tools", "--no-context-files", "--no-skills", "--no-rules")
	} else {
		args = append(args, "--no-extensions")
		// HydraRe skills are plain files and are loaded explicitly through
		// hydrare_intel skill_load or read. Do not make OMP scan and list every
		// skill into the system prompt on each session start.
		args = append(args, "--no-skills")
		if extensionPath != "" {
			args = append(args, "--extension", extensionPath)
		}
		if len(spec.ToolAllowlist) > 0 {
			args = append(args, "--tools", strings.Join(spec.ToolAllowlist, ","))
		}
	}

	env := r.childEnv(isolatedHome)
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir = workspace
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	stderr := &tailBuffer{limit: 32 << 10}
	if err = cmd.Start(); err != nil {
		return "", fmt.Errorf("启动 omp 失败：%w", err)
	}
	tree := newProcessTree(cmd.Process.Pid)
	defer tree.close()
	// OMP aborts a session once its RPC output spool exceeds 128 MiB
	// ("RPC output delivery failed ... spool limit exceeded"), which showed up
	// as "omp 进程提前结束" after long subagent bursts while slow callbacks held
	// the main loop. Drain stdout into an unbounded in-memory queue so the pipe
	// keeps flowing regardless of callback latency.
	frames := make(chan map[string]any, 256)
	rpcFrames := newRPCFrameQueue()
	readErr := make(chan error, 1)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		readErr <- r.readFrames(runCtx, stdout, rpcFrames.push)
		rpcFrames.close()
	}()
	go func() {
		defer close(frames)
		for {
			frame, ok := rpcFrames.pop()
			if !ok {
				return
			}
			select {
			case frames <- frame:
			case <-runCtx.Done():
				return
			}
		}
	}()
	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		_, _ = io.Copy(stderr, stderrPipe)
	}()

	var writeMu sync.Mutex
	send := func(frame map[string]any) error {
		raw, err := json.Marshal(frame)
		if err != nil {
			return err
		}
		writeMu.Lock()
		defer writeMu.Unlock()
		_, err = stdin.Write(append(raw, '\n'))
		return err
	}
	closeStdin := func() {
		writeMu.Lock()
		_ = stdin.Close()
		writeMu.Unlock()
	}
	phase("requesting_model")

	var promptID = "prompt-1"
	var promptDone, waitSettled bool
	var promptErr error
	var lastText string
	var ready bool
	readyTimer := time.NewTimer(rpcReadyTimeout)
	defer readyTimer.Stop()

	// Only the main goroutine closes frames/decides exit, so drainers here
	// may safely run after it stops consuming frames during shutdown.
	drainFrames := func() {
		go func() {
			for range frames {
			}
		}()
	}
	shutdown := func(gracefulFor time.Duration, abort bool) error {
		if abort {
			_ = send(map[string]any{"id": "abort-shutdown", "type": "abort"})
		}
		closeStdin()
		drainFrames()
		exited := false
		if gracefulFor > 0 {
			timer := time.NewTimer(gracefulFor)
			select {
			case <-readerDone:
				exited = true
			case <-timer.C:
			}
			timer.Stop()
		}
		if !exited && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = stdout.Close()
		_ = stderrPipe.Close()
		select {
		case <-readerDone:
		case <-time.After(2 * time.Second):
		}
		select {
		case <-stderrDone:
		case <-time.After(time.Second):
		}
		waitCh := make(chan error, 1)
		go func() { waitCh <- cmd.Wait() }()
		var waitErr error
		select {
		case waitErr = <-waitCh:
		case <-time.After(shutdownTimeout):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			select {
			case waitErr = <-waitCh:
			case <-time.After(time.Second):
				waitErr = errors.New("omp wait timeout")
			}
		}
		cancelRun()
		return waitErr
	}
	finish := func(err error) (string, error) {
		waitErr := shutdown(shutdownTimeout, false)
		if err != nil {
			detail := strings.TrimSpace(stderr.String())
			if detail != "" {
				return "", fmt.Errorf("%w（omp: %s）", err, truncate(detail, 1200))
			}
			return "", err
		}
		if waitErr != nil && lastText == "" {
			return "", fmt.Errorf("omp 进程异常退出：%w（%s）", waitErr, truncate(strings.TrimSpace(stderr.String()), 1200))
		}
		return cleanFinalText(lastText), nil
	}

	sendInitial := func() error {
		if ready {
			return nil
		}
		ready = true
		if err := send(map[string]any{"id": "protocol-1", "type": "negotiate_protocol", "protocolVersion": 2}); err != nil {
			return err
		}
		_ = send(map[string]any{"id": "subs-1", "type": "set_subagent_subscription", "level": "progress"})
		prompt := strings.TrimSpace(spec.Prompt)
		if prompt == "" {
			prompt = "请继续当前任务并返回最终结果。"
		}
		if spec.Snapshot != nil && len(spec.Snapshot.Messages) > 0 {
			var b strings.Builder
			for _, message := range spec.Snapshot.Messages {
				text := strings.TrimSpace(message.Text)
				if text == "" {
					continue
				}
				role := message.Role
				if role == "" {
					role = "user"
				}
				fmt.Fprintf(&b, "[%s]\n%s\n\n", role, text)
			}
			if b.Len() > 0 {
				b.WriteString("---\n\n")
				b.WriteString(prompt)
				prompt = b.String()
			}
		}
		return send(map[string]any{"id": promptID, "type": "prompt", "message": prompt})
	}

	for {
		select {
		case <-ctx.Done():
			_ = shutdown(2*time.Second, true)
			return "", ctx.Err()
		case <-readyTimer.C:
			if !ready {
				_ = shutdown(0, false)
				return "", fmt.Errorf("omp 启动超时：%s", truncate(strings.TrimSpace(stderr.String()), 1200))
			}
		case frame, ok := <-frames:
			if !ok {
				readError := <-readErr
				if !promptDone {
					if readError != nil && !errors.Is(readError, io.EOF) {
						return finish(fmt.Errorf("omp RPC 读取失败：%w", readError))
					}
					return finish(fmt.Errorf("omp 进程提前结束"))
				}
				if promptErr != nil {
					return finish(promptErr)
				}
				return finish(nil)
			}
			kind := stringValue(frame["type"])
			if kind == "ready" {
				if err = sendInitial(); err != nil {
					return finish(err)
				}
				continue
			}
			if err = r.handleFrame(frame); err != nil {
				return finish(err)
			}
			switch kind {
			case "response":
				if stringValue(frame["id"]) == promptID {
					if success, _ := frame["success"].(bool); !success {
						promptErr = fmt.Errorf("omp prompt 失败：%s", stringValue(frame["error"]))
						promptDone = true
						return finish(promptErr)
					}
					if data, ok := frame["data"].(map[string]any); ok {
						if invoked, ok := data["agentInvoked"].(bool); ok && !invoked {
							promptDone = true
							return finish(nil)
						}
					}
				}
			case "prompt_result":
				if stringValue(frame["id"]) != promptID {
					continue
				}
				status := stringValue(frame["status"])
				if status == "error" {
					promptErr = ompPromptError(frame["error"])
					promptDone = true
					return finish(promptErr)
				}
				if status != "" && status != "completed" {
					promptErr = fmt.Errorf("omp 任务未完成（%s）：%s", status, frameErrorText(frame["error"]))
					promptDone = true
					return finish(promptErr)
				}
				promptDone = true
				settled, _ := frame["sessionSettled"].(bool)
				if !settled {
					waitSettled = true
					continue
				}
				return finish(nil)
			case "session_settled":
				if promptDone && waitSettled {
					return finish(nil)
				}
			case "agent_end":
				if text := lastAssistantTextFromAgentEnd(frame["messages"]); text != "" {
					lastText = text
				}
			case "message_end":
				if text, usage, calls, failure, ok := r.messageEnd(frame); ok {
					frameMessage, _ := frame["message"].(map[string]any)
					durationMS := int64Value(frameMessage["duration"])
					if failure != "" {
						r.recordModelCall(stringValue(frame["messageId"]), "", usage, failure, durationMS)
						continue
					}
					if text != "" {
						lastText = text
					}
					if r.cb.Usage != nil && usage != nil {
						_ = r.gate.call(func() error { return r.cb.Usage(threadID, *usage) })
					}
					r.recordModelCall(stringValue(frame["messageId"]), text, usage, "", durationMS)
					if text != "" && r.cb.Message != nil {
						_ = r.gate.call(func() error {
							return r.cb.Message(agent.MessageObservation{ThreadID: threadID, TurnID: r.currentTurn(), ItemID: stringValue(frame["messageId"]), Text: text, Completed: true})
						})
					}
					if len(calls) > 0 {
						r.stateMu.Lock()
						for id, call := range calls {
							r.toolCalls[id] = call
						}
						r.stateMu.Unlock()
					}
				}
			case "message_update":
				r.handleMessageUpdate(frame)
			case "tool_execution_start":
				r.handleToolStart(frame)
			case "tool_execution_end":
				r.handleToolEnd(frame)
			case "subagent_lifecycle", "subagent_progress", "subagent_event":
				r.handleSubagent(frame)
			case "extension_error":
				if r.cb.Event != nil {
					text := fmt.Sprintf("omp 扩展错误：%s %s", stringValue(frame["extensionPath"]), frameErrorText(frame["error"]))
					_ = r.gate.call(func() error { return r.cb.Event("error", text) })
				}
			case "rpc_frame_error":
				return finish(fmt.Errorf("omp RPC 帧超限：%s", frameErrorText(frame["error"])))
			}
			if promptDone && waitSettled && kind == "session_settled" {
				return finish(nil)
			}
		}
	}
}

func (r *runner) childEnv(isolatedHome string) []string {
	env := append([]string(nil), r.spec.Env...)
	if len(env) == 0 {
		// Reporter/recorder/capture-doctor/side-question specs do not always
		// carry a shell environment; OMP still needs the host OS basics
		// (SystemRoot, PATH, TEMP) to start. Provider credentials and host
		// OMP paths are filtered out below regardless.
		env = os.Environ()
	}
	overrides := map[string]string{
		"HOME":                        isolatedHome,
		"USERPROFILE":                 isolatedHome,
		"PI_CODING_AGENT_DIR":         r.agentDir,
		"PI_CODING_AGENT_SESSION_DIR": r.sessionDir,
		"PI_NO_TITLE":                 "1",
		"HYDRARE_OMP_API_KEY":         r.provider.Token,
		"HYDRARE_OMP_THREAD":          r.threadID,
		"OMP_MCP_STARTUP_TIMEOUT_MS":  "5000",
		"OMP_DAEMON_DIR":              r.daemonDir,
		"OMP_DAEMON_IDLE_GRACE_MS":    "1",
	}
	if r.guardURL != "" {
		overrides["HYDRARE_OMP_GUARD_URL"] = r.guardURL
		overrides["HYDRARE_OMP_GUARD_TOKEN"] = r.guardToken
	}
	if proxy := hostProviderProxy(r.provider.BaseURL); proxy != "" {
		overrides["PI_PROXY_HYDRARE"] = proxy
	} else {
		existingNoProxy := ""
		for _, item := range env {
			key, value, ok := strings.Cut(item, "=")
			if ok && strings.EqualFold(key, "NO_PROXY") {
				existingNoProxy = value
				break
			}
		}
		noProxy := providerNoProxy(existingNoProxy, r.provider)
		overrides["NO_PROXY"] = noProxy
		overrides["no_proxy"] = noProxy
	}
	drop := map[string]bool{}
	for _, key := range providerEnvKeys() {
		drop[strings.ToUpper(key)] = true
	}
	// Never inherit host profile/XDG/daemon endpoints: a task must stay inside
	// its own HydraRe state tree instead of reaching the user's omp processes.
	for _, key := range []string{
		"XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME",
		"PI_PROFILE", "OMP_PROFILE", "PI_CONFIG_DIR",
		"OMP_DAEMON_TCP", "OMP_DAEMON_RESUME", "OMP_DAEMON_DIR",
	} {
		drop[strings.ToUpper(key)] = true
	}
	out := make([]string, 0, len(env)+len(overrides))
	seen := map[string]bool{}
	for _, item := range env {
		key, _, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		upper := strings.ToUpper(key)
		if _, overridden := overrides[upper]; overridden || drop[upper] || strings.HasPrefix(upper, "PI_PROXY") {
			continue
		}
		seen[upper] = true
		out = append(out, item)
	}
	for key, value := range overrides {
		if seen[strings.ToUpper(key)] {
			continue
		}
		out = append(out, key+"="+value)
	}
	return out
}

func (r *runner) handleFrame(frame map[string]any) error {
	switch stringValue(frame["type"]) {
	case "turn_start":
		r.stateMu.Lock()
		r.turnCount++
		r.turnID = fmt.Sprintf("turn_%d", r.turnCount)
		r.stateMu.Unlock()
		if r.cb.Phase != nil {
			_ = r.gate.call(func() error { return r.cb.Phase(r.threadID, "streaming") })
		}
	case "agent_start":
		if r.cb.Phase != nil {
			_ = r.gate.call(func() error { return r.cb.Phase(r.threadID, "requesting_model") })
		}
	}
	return nil
}

// rpcFrameQueue is an unbounded FIFO so stdout is always drained even when the
// single frame consumer is busy with synchronous callbacks.
type rpcFrameQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	items  []map[string]any
	closed bool
}

func newRPCFrameQueue() *rpcFrameQueue {
	q := &rpcFrameQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *rpcFrameQueue) push(frame map[string]any) {
	q.mu.Lock()
	q.items = append(q.items, frame)
	q.mu.Unlock()
	q.cond.Signal()
}

func (q *rpcFrameQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.cond.Broadcast()
}

func (q *rpcFrameQueue) pop() (map[string]any, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.items) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.items) == 0 {
		return nil, false
	}
	frame := q.items[0]
	q.items[0] = nil
	q.items = q.items[1:]
	return frame, true
}

func (r *runner) readFrames(ctx context.Context, reader io.Reader, emit func(map[string]any)) error {
	buf := bufio.NewReaderSize(reader, 1<<20)
	chunks := map[string]*chunkAccumulator{}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line, err := buf.ReadBytes('\n')
		if len(line) > 0 {
			line = []byte(strings.TrimSpace(string(line)))
			if len(line) > 0 && line[0] == '{' {
				var frame map[string]any
				if json.Unmarshal(line, &frame) != nil {
					continue
				}
				if stringValue(frame["type"]) == "rpc_chunk" {
					chunkID := stringValue(frame["chunkId"])
					acc := chunks[chunkID]
					if acc == nil {
						acc = &chunkAccumulator{}
						chunks[chunkID] = acc
					}
					complete, err := acc.add(frame)
					if err != nil {
						return err
					}
					if complete == nil {
						continue
					}
					delete(chunks, chunkID)
					frame = complete
				}
				emit(frame)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

type chunkAccumulator struct {
	count  int
	length int
	parts  [][]byte
}

func (c *chunkAccumulator) add(frame map[string]any) (map[string]any, error) {
	index := intValue(frame["index"])
	count := intValue(frame["count"])
	length := intValue(frame["byteLength"])
	data, _ := frame["data"].(string)
	if c.count == 0 {
		c.count, c.length = count, length
		c.parts = make([][]byte, count)
	}
	if count != c.count || index < 0 || index >= c.count {
		return nil, fmt.Errorf("invalid rpc chunk sequence")
	}
	part, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, err
	}
	c.parts[index] = part
	for _, part := range c.parts {
		if part == nil {
			return nil, nil
		}
	}
	raw := make([]byte, 0, c.length)
	for _, part := range c.parts {
		raw = append(raw, part...)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *runner) currentTurn() string {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	return r.turnID
}

func (r *runner) recordModelCall(messageID, text string, usage *agent.TokenUsage, failure string, durationMS int64) {
	if r.modelDB == nil {
		return
	}
	if strings.TrimSpace(messageID) == "" {
		messageID = randomHex(12)
	}
	stamp := localtime.Stamp()
	model := r.spec.Model
	if strings.TrimSpace(model) == "" {
		model = r.provider.Model
	}
	status := "completed"
	var response *contract.Response
	if failure != "" {
		status = "failed"
	} else {
		response = &contract.Response{Text: text}
	}
	call := storage.ModelCall{
		ID: "omp_" + messageID, TaskID: r.spec.TaskID, SessionID: r.threadID,
		TurnID: r.currentTurn(), RoleID: r.spec.RoleID, Model: model,
		ProviderID: r.spec.ProviderID, ProviderName: r.spec.ProviderName,
		Operation: "turn", Status: status, StartedAt: stamp, EndedAt: stamp,
		DurationMS: durationMS, Response: response, Error: failure,
	}
	if usage != nil {
		call.Usage = contract.Usage{Input: usage.Input, Output: usage.Output, Cached: usage.Cached, Reasoning: usage.Reasoning, Total: usage.Total}
	}
	_ = r.modelDB.SaveModelCall(call)
}

func (r *runner) handleMessageUpdate(frame map[string]any) {
	event, _ := frame["assistantMessageEvent"].(map[string]any)
	if event == nil {
		return
	}
	if stringValue(event["type"]) != "text_delta" {
		return
	}
	delta := stringValue(event["delta"])
	if delta == "" {
		return
	}
	if r.cb.Message != nil {
		_ = r.gate.call(func() error {
			return r.cb.Message(agent.MessageObservation{ThreadID: r.threadID, TurnID: r.currentTurn(), ItemID: stringValue(frame["messageId"]), Text: delta})
		})
	}
}

func (r *runner) messageEnd(frame map[string]any) (string, *agent.TokenUsage, map[string]toolCallInfo, string, bool) {
	message, _ := frame["message"].(map[string]any)
	if message == nil || stringValue(message["role"]) != "assistant" {
		return "", nil, nil, "", false
	}
	text := messageText(message)
	failure := ""
	if strings.EqualFold(stringValue(message["stopReason"]), "error") {
		failure = strings.TrimSpace(stringValue(message["errorMessage"]))
		if failure == "" {
			failure = "模型调用失败"
		}
	}
	var usage *agent.TokenUsage
	if u, ok := message["usage"].(map[string]any); ok {
		value := agent.TokenUsage{
			Input:  int64Value(u["input"]),
			Output: int64Value(u["output"]),
			Cached: int64Value(u["cacheRead"]),
			Total:  int64Value(u["totalTokens"]),
		}
		if value.Total == 0 {
			value.Total = value.Input + value.Output
		}
		if value.Reasoning == 0 {
			value.Reasoning = int64Value(u["reasoning"])
		}
		usage = &value
	}
	calls := map[string]toolCallInfo{}
	if content, ok := message["content"].([]any); ok {
		for _, item := range content {
			block, _ := item.(map[string]any)
			if block == nil || stringValue(block["type"]) != "toolCall" {
				continue
			}
			id := stringValue(block["id"])
			name := stringValue(block["name"])
			if id == "" || name == "" {
				continue
			}
			raw, _ := json.Marshal(block["arguments"])
			calls[id] = toolCallInfo{Name: name, Args: raw}
		}
	}
	return text, usage, calls, failure, true
}

func messageText(message map[string]any) string {
	content, _ := message["content"].([]any)
	var b strings.Builder
	for _, item := range content {
		block, _ := item.(map[string]any)
		if block == nil {
			continue
		}
		switch stringValue(block["type"]) {
		case "text":
			b.WriteString(stringValue(block["text"]))
		}
	}
	return b.String()
}

func lastAssistantTextFromAgentEnd(raw any) string {
	messages, _ := raw.([]any)
	for i := len(messages) - 1; i >= 0; i-- {
		message, _ := messages[i].(map[string]any)
		if message == nil || stringValue(message["role"]) != "assistant" {
			continue
		}
		if text := messageText(message); strings.TrimSpace(text) != "" {
			return text
		}
	}
	return ""
}

func (r *runner) handleToolStart(frame map[string]any) {
	id := stringValue(frame["toolCallId"])
	name := stringValue(frame["toolName"])
	if id == "" || name == "" {
		return
	}
	args, _ := json.Marshal(frame["args"])
	r.stateMu.Lock()
	blocked := r.blockedTools[id]
	r.pending[id] = toolCallInfo{Name: name, Args: args}
	r.stateMu.Unlock()
	if blocked {
		return
	}
	r.emitOperation(id, name, args, "started", "running", nil)
}

func (r *runner) handleToolEnd(frame map[string]any) {
	id := stringValue(frame["toolCallId"])
	name := stringValue(frame["toolName"])
	if id == "" {
		return
	}
	result, _ := frame["result"].(map[string]any)
	isError, _ := frame["isError"].(bool)
	if result != nil {
		if flag, ok := result["isError"].(bool); ok {
			isError = flag
		}
	}
	r.stateMu.Lock()
	blocked := r.blockedTools[id]
	delete(r.blockedTools, id)
	info, ok := r.pending[id]
	if !ok {
		info, ok = r.toolCalls[id]
	}
	delete(r.pending, id)
	r.stateMu.Unlock()
	if blocked {
		return
	}
	if name == "" {
		name = info.Name
	}
	if !ok || len(info.Args) == 0 || string(info.Args) == "null" {
		info = toolCallInfo{Name: name, Args: json.RawMessage(`{}`)}
	}
	text := toolResultText(result)
	if name == "bash" && r.cb.Command != nil {
		var args struct{ Command string }
		_ = json.Unmarshal(info.Args, &args)
		code := toolExitCode(result, isError)
		_ = r.gate.call(func() error {
			return r.cb.Command(agent.CommandObservation{ID: id, ThreadID: r.threadID, Command: args.Command, CWD: r.workspace, Output: text, ExitCode: &code})
		})
	}
	var errRaw json.RawMessage
	if isError {
		raw, _ := json.Marshal(text)
		errRaw = raw
	}
	status := "completed"
	if isError {
		status = "failed"
	}
	r.emitOperation(id, name, info.Args, "completed", status, errRaw)
}

func toolResultText(result map[string]any) string {
	if result == nil {
		return ""
	}
	content, _ := result["content"].([]any)
	var b strings.Builder
	for _, item := range content {
		block, _ := item.(map[string]any)
		if block == nil {
			continue
		}
		if stringValue(block["type"]) == "text" {
			b.WriteString(stringValue(block["text"]))
		}
	}
	return b.String()
}

func toolExitCode(result map[string]any, isError bool) int {
	if result != nil {
		if details, ok := result["details"].(map[string]any); ok {
			if trace, ok := details["trace"].(map[string]any); ok {
				if _, ok := trace["status"]; ok {
					return intValue(trace["status"])
				}
			}
			if code, ok := details["exitCode"]; ok {
				return intValue(code)
			}
		}
	}
	if isError {
		return 1
	}
	return 0
}

func (r *runner) emitOperation(id, name string, args json.RawMessage, phase, status string, errRaw json.RawMessage) {
	if r.cb.Operation == nil {
		return
	}
	typ, server, remote := r.operationType(name)
	op := agent.OperationObservation{
		ID: id, ThreadID: r.threadID, Type: typ, Phase: phase, Status: status,
		Tool: name, Server: server, Arguments: args, CWD: r.workspace, Error: errRaw,
	}
	if server != "" {
		op.Tool = server + "__" + remote
	}
	_ = r.gate.call(func() error { return r.cb.Operation(op) })
}

func (r *runner) operationType(toolName string) (typ, server, remote string) {
	if server, remote, ok := r.splitMCPTool(toolName); ok {
		return "mcpToolCall", server, remote
	}
	switch toolName {
	case "bash":
		return "commandExecution", "", ""
	case "write", "edit", "ast_edit":
		return "fileChange", "", ""
	case "web_search", "web_fetch":
		return "webSearch", "", ""
	default:
		return "dynamicToolCall", "", ""
	}
}

func (r *runner) splitMCPTool(toolName string) (server, remote string, ok bool) {
	if !strings.HasPrefix(toolName, "mcp__") {
		return "", "", false
	}
	rest := strings.TrimPrefix(toolName, "mcp__")
	best := ""
	for _, item := range r.spec.Servers {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		if len(id) > len(best) && strings.HasPrefix(rest, id+"_") {
			best = id
		}
	}
	if best == "" {
		return "", "", false
	}
	remote = strings.TrimPrefix(rest, best+"_")
	remote = strings.TrimPrefix(remote, "_")
	if remote == "" {
		return "", "", false
	}
	return best, remote, true
}

func (r *runner) handleSubagent(frame map[string]any) {
	if r.cb.Subagent == nil {
		return
	}
	kind := stringValue(frame["type"])
	// OMP v2 frames wrap their fields in payload; accept flat shapes too.
	payload, _ := frame["payload"].(map[string]any)
	if payload == nil {
		payload = frame
	}
	emit := func(subID, role, kind, status, text, prompt string) {
		_ = r.gate.call(func() error {
			return r.cb.Subagent(agent.SubagentEvent{
				AssignmentID: subID, Tool: "task", ThreadID: subID, ParentThreadID: r.threadID,
				Role: role, Nickname: subID, Kind: kind, Status: status, Text: text, Prompt: prompt,
			})
		})
	}
	switch kind {
	case "subagent_lifecycle":
		subID := firstString(payload, "id", "subagentId", "agentId")
		if subID == "" {
			subID = "omp-worker"
		}
		role := firstString(payload, "agent", "role", "name", "subagentId")
		status := stringValue(payload["status"])
		text := firstString(payload, "text", "summary", "message", "result")
		r.stateMu.Lock()
		seen := r.subagentSeen[subID]
		r.subagentSeen[subID] = true
		terminal := r.subagentDone[subID]
		if status == "completed" || status == "failed" || status == "aborted" || status == "cancelled" {
			if !terminal {
				r.subagentDone[subID] = true
			} else {
				terminal = true
			}
		}
		r.stateMu.Unlock()
		if !seen && status == "started" {
			emit(subID, role, "started", "running", "", "")
		}
		if !terminal {
			switch status {
			case "completed", "failed", "aborted", "cancelled":
				emit(subID, role, "turn", status, text, "")
			}
		}
	case "subagent_progress":
		progress, _ := payload["progress"].(map[string]any)
		if progress == nil {
			progress = payload
		}
		subID := firstString(progress, "id", "subagentId")
		if subID == "" {
			subID = firstString(payload, "id", "subagentId")
		}
		if subID == "" {
			subID = "omp-worker"
		}
		role := firstString(payload, "agent", "role", "name")
		if role == "" {
			role = firstString(progress, "agent", "role", "name")
		}
		status := stringValue(progress["status"])
		if status == "" {
			status = "running"
		}
		brief := firstString(payload, "task", "assignment")
		if brief == "" {
			brief = firstString(progress, "task", "assignment")
		}
		r.stateMu.Lock()
		assigned := r.subagentBriefed[subID]
		r.subagentBriefed[subID] = true
		r.subagentSeen[subID] = true
		r.stateMu.Unlock()
		if !assigned && strings.TrimSpace(brief) != "" {
			emit(subID, role, "assignment", "running", "", brief)
		}
		if status == "running" || status == "pending" {
			if text := subagentProgressText(progress); text != "" {
				emit(subID, role, "message", status, text, "")
			}
		}
	case "subagent_event":
		subID := firstString(payload, "id", "subagentId")
		if subID == "" {
			subID = "omp-worker"
		}
		role := firstString(payload, "agent", "role", "name")
		if event, ok := payload["event"].(map[string]any); ok {
			if stringValue(event["type"]) == "agent_end" {
				if result := lastAssistantTextFromAgentEnd(event["messages"]); result != "" {
					emit(subID, role, "turn", "completed", result, "")
				}
			}
		}
	}
}

func subagentProgressText(progress map[string]any) string {
	parts := []string{}
	seen := map[string]bool{}
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		parts = append(parts, value)
	}
	add(stringValue(progress["lastIntent"]))
	add(stringValue(progress["stage"]))
	if tool := strings.TrimSpace(stringValue(progress["currentTool"])); tool != "" {
		add("工具 " + tool)
	}
	if recent, ok := progress["recentOutput"].([]any); ok {
		for i := len(recent) - 1; i >= 0; i-- {
			if line := strings.TrimSpace(fmt.Sprint(recent[i])); line != "" && line != "<nil>" {
				add(line)
				break
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return truncate(strings.Join(parts, " · "), 500)
}

func (r *runner) startGuardServer(ctx context.Context) error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	r.guardToken = randomHex(24)
	r.guardListener = listener
	r.guardURL = "http://" + listener.Addr().String() + "/guard"
	mux := http.NewServeMux()
	mux.HandleFunc("POST /guard", r.handleGuard)
	r.guardServer = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	guardCtx, cancel := context.WithCancel(ctx)
	r.guardCancel = cancel
	go func() { _ = r.guardServer.Serve(listener) }()
	go func() {
		<-guardCtx.Done()
		_ = r.guardServer.Close()
	}()
	return nil
}

func (r *runner) closeGuardServer() {
	if r.guardCancel != nil {
		r.guardCancel()
	}
	if r.guardServer != nil {
		_ = r.guardServer.Close()
	}
	if r.guardListener != nil {
		_ = r.guardListener.Close()
	}
}

func (r *runner) handleGuard(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get("Authorization") != "Bearer "+r.guardToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var body struct {
		ToolName   string         `json:"toolName"`
		Input      map[string]any `json:"input"`
		ToolCallID string         `json:"toolCallId"`
	}
	if err := json.NewDecoder(io.LimitReader(req.Body, 4<<20)).Decode(&body); err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"allow": false, "reason": "invalid guard request"})
		return
	}
	decision := r.evaluateGuard(req.Context(), body.ToolName, body.Input, body.ToolCallID)
	_ = json.NewEncoder(w).Encode(decision)
}

func (r *runner) deniedTool(callID, tool string, server, remote string, args json.RawMessage, decision agent.ApprovalDecision) map[string]any {
	if callID != "" {
		r.stateMu.Lock()
		if r.blockedTools == nil {
			r.blockedTools = map[string]bool{}
		}
		r.blockedTools[callID] = true
		r.stateMu.Unlock()
	}
	reason := strings.TrimSpace(decision.Reason)
	if reason == "" {
		reason = "blocked by HydraRe guard"
	}
	decision.Allow = false
	decision.Reason = reason
	decision.Status = "not_executed"
	if decision.Origin == "" {
		decision.Origin = "platform_guard"
	}
	errRaw, _ := json.Marshal(decision)
	if r.cb.Operation != nil {
		toolName := tool
		if server != "" {
			toolName = server + "__" + remote
		}
		_ = r.gate.call(func() error {
			return r.cb.Operation(agent.OperationObservation{
				ID: callID, ThreadID: r.threadID, Type: "dynamicToolCall", Phase: "blocked", Status: "not_executed",
				Tool: toolName, Server: server, Arguments: args, Error: errRaw, CWD: r.workspace,
			})
		})
	}
	return map[string]any{"allow": false, "reason": reason}
}

func (r *runner) evaluateGuard(ctx context.Context, toolName string, input map[string]any, callID string) map[string]any {
	server, remote, isMCP := r.splitMCPTool(toolName)
	tool := toolName
	platform := false
	readURL := ""
	if isMCP {
		tool = server + "__" + remote
		for _, item := range r.spec.Servers {
			if item.ID == server && item.Transport == "inprocess" {
				platform = true
			}
		}
	} else {
		if toolName == "read" {
			readURL = urlReadTarget(input)
		}
		switch {
		case toolName == "bash":
			tool = "shell"
		case toolName == "read" && readURL != "":
			// OMP's read tool also fetches HTTP(S) URLs. Route those through the
			// same HTTP policy/audit path as HydraRe's former web_fetch tool.
			tool = "web_fetch"
			input = map[string]any{"url": readURL}
		}
	}
	args, _ := json.Marshal(input)
	if len(args) == 0 || string(args) == "null" {
		args = []byte("{}")
	}
	if !isMCP && !r.spec.Network && (toolName == "web_search" || readURL != "") {
		return r.deniedTool(callID, tool, server, remote, args, agent.ApprovalDecision{
			Reason: "当前任务未启用联网，Web 工具被拒绝执行。", Rule: "network_disabled",
		})
	}
	request := agent.ToolUseRequest{
		Tool: tool, Server: server, RemoteTool: remote, Platform: platform,
		TaskID: r.spec.TaskID, ThreadID: r.threadID, TurnID: r.currentTurn(), CallID: callID,
		CWD: r.workspace, Arguments: args,
	}
	if r.cb.BeforeTool == nil {
		if r.spec.RequireToolGuard {
			return r.deniedTool(callID, tool, server, remote, args, agent.ApprovalDecision{
				Reason: "HydraRe 工具护栏不可用，拒绝执行", Rule: "guard_unavailable",
			})
		}
		return map[string]any{"allow": true}
	}
	var decision agent.ApprovalDecision
	var err error
	_ = r.gate.call(func() error {
		decision, err = r.cb.BeforeTool(ctx, request)
		return nil
	})
	if err != nil {
		return r.deniedTool(callID, tool, server, remote, args, agent.ApprovalDecision{
			Reason: "HydraRe 护栏校验失败：" + err.Error(), Rule: "guard_error",
		})
	}
	if !decision.Allow {
		return r.deniedTool(callID, tool, server, remote, args, decision)
	}
	return map[string]any{"allow": true}
}

func urlReadTarget(input map[string]any) string {
	for _, key := range []string{"path", "file_path", "url"} {
		value := strings.TrimSpace(stringValue(input[key]))
		lower := strings.ToLower(value)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
			return value
		}
	}
	return ""
}

type tailBuffer struct {
	mu    sync.Mutex
	limit int
	data  []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, p...)
	if len(b.data) > b.limit {
		b.data = b.data[len(b.data)-b.limit:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.ToValidUTF8(string(b.data), "")
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func firstString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if s := strings.TrimSpace(stringValue(m[key])); s != "" {
			return s
		}
	}
	return ""
}

func intValue(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	default:
		return 0
	}
}

func int64Value(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int:
		return int64(n)
	case int64:
		return n
	case json.Number:
		i, _ := n.Int64()
		return i
	default:
		return 0
	}
}

func frameErrorText(v any) string {
	switch e := v.(type) {
	case string:
		return e
	case map[string]any:
		if message := stringValue(e["message"]); message != "" {
			return message
		}
		raw, _ := json.Marshal(e)
		return string(raw)
	default:
		raw, _ := json.Marshal(v)
		return string(raw)
	}
}

// ompPromptError turns OMP's provider error object into the typed model error
// HydraRe's runtime classifies as a model-service block. OMP's own attempt
// count is already exhausted; keep its retryable flag only for diagnostics.
func ompPromptError(raw any) error {
	apiErr := &modelapi.APIError{Phase: "transport", Code: "transport_error", Message: frameErrorText(raw)}
	if obj, ok := raw.(map[string]any); ok {
		if message := strings.TrimSpace(stringValue(obj["message"])); message != "" {
			apiErr.Message = message
		}
		if status := intValue(obj["httpStatus"]); status > 0 {
			apiErr.Phase, apiErr.Code, apiErr.HTTPStatus = "http", "upstream_http_error", status
		}
		if code := strings.TrimSpace(stringValue(obj["code"])); code != "" {
			apiErr.Code = code
		}
		if retryable, ok := obj["retryable"].(bool); ok {
			apiErr.Retryable = retryable
		}
	}
	lower := strings.ToLower(apiErr.Message)
	if apiErr.HTTPStatus == 0 && (strings.Contains(lower, "connection refused") || strings.Contains(lower, "couldn't connect") ||
		strings.Contains(lower, "econnrefused") || strings.Contains(lower, "unreachable") || strings.Contains(lower, "fetch failed")) {
		apiErr.Code, apiErr.Retryable = "endpoint_unreachable", false
	}
	return apiErr
}

func cleanFinalText(value string) string {
	trimmed := strings.TrimSpace(value)
	if strings.HasPrefix(trimmed, "```") && strings.HasSuffix(trimmed, "```") && len(trimmed) >= 6 {
		body := strings.TrimPrefix(trimmed, "```")
		if newline := strings.IndexByte(body, '\n'); newline >= 0 {
			body = body[newline+1:]
		}
		body = strings.TrimSuffix(body, "```")
		if candidate := strings.TrimSpace(body); candidate != "" {
			return candidate
		}
	}
	return trimmed
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit] + "…"
}
