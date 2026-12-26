package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hydrare/internal/host"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type stderrBuffer struct {
	mu    sync.Mutex
	b     []byte
	limit int
}

func (s *stderrBuffer) Write(p []byte) (int, error) {
	if s == nil {
		return len(p), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(p)
	if n >= s.limit {
		s.b = append(s.b[:0], p[n-s.limit:]...)
	} else {
		if len(s.b)+n > s.limit {
			s.b = append(s.b[:0], s.b[len(s.b)+n-s.limit:]...)
		}
		s.b = append(s.b, p...)
	}
	return n, nil
}

func (s *stderrBuffer) Summary() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	raw := string(s.b)
	s.mu.Unlock()
	text := strings.Join(strings.Fields(strings.ToValidUTF8(raw, "")), " ")
	runes := []rune(text)
	if len(runes) > 600 {
		return "…" + string(runes[len(runes)-600:])
	}
	return text
}

type mcpReply struct {
	raw json.RawMessage
	err error
}

// Client speaks MCP over stdio or HTTP. Stdio calls are multiplexed by JSON-RPC
// id so parallel workers can keep multiple analysis calls in flight on one
// server process instead of serializing behind a single client lock.
type Client struct {
	mu       sync.Mutex
	next     int
	session  string
	pendingM sync.Mutex
	pending  map[string]chan mcpReply
	readErr  error
	readOnce sync.Once
	writeMu  sync.Mutex
	input    io.WriteCloser
	scan     *bufio.Scanner
	stderr   *stderrBuffer
	close    func()
	url      string
	token    string
	http     *http.Client
}

func Attach(in io.WriteCloser, out io.Reader, closeFn func()) *Client {
	s := bufio.NewScanner(out)
	s.Buffer(make([]byte, 65536), 16<<20)
	c := &Client{input: in, scan: s, close: closeFn, pending: map[string]chan mcpReply{}}
	c.startReader()
	return c
}
func Stdio(ctx context.Context, command string, args, env []string, cwd string) (*Client, error) {
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Dir = cwd
	cmd.Env = env
	cmd.WaitDelay = time.Second
	stderr := &stderrBuffer{limit: 4096}
	cmd.Stderr = stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	process, err := host.Start(cmd)
	if err != nil {
		return nil, err
	}
	var once sync.Once
	client := Attach(in, out, func() { once.Do(func() { in.Close(); process.Kill(); process.Wait() }) })
	client.stderr = stderr
	return client, nil
}
func HTTP(url, token string) *Client {
	return &Client{url: url, token: token, http: &http.Client{Timeout: 2 * time.Minute}}
}
func (c *Client) Close() {
	if c.close != nil {
		c.close()
	}
	c.failPending(fmt.Errorf("MCP client closed"))
}

func (c *Client) startReader() {
	c.readOnce.Do(func() {
		go c.readLoop()
	})
}

func (c *Client) readLoop() {
	defer func() {
		err := c.scan.Err()
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		if detail := c.stderr.Summary(); detail != "" {
			err = fmt.Errorf("%w (%s)", err, detail)
		}
		c.failPending(err)
	}()
	for c.scan.Scan() {
		line := bytes.TrimSpace(c.scan.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var packet struct {
			ID     any             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int
				Message string
			} `json:"error"`
		}
		if json.Unmarshal(line, &packet) != nil || packet.ID == nil {
			continue
		}
		key := fmt.Sprint(packet.ID)
		c.pendingM.Lock()
		ch := c.pending[key]
		delete(c.pending, key)
		c.pendingM.Unlock()
		if ch == nil {
			continue
		}
		if packet.Error != nil {
			ch <- mcpReply{err: fmt.Errorf("MCP error %d: %s", packet.Error.Code, packet.Error.Message)}
		} else {
			ch <- mcpReply{raw: packet.Result}
		}
	}
}

func (c *Client) failPending(err error) {
	c.pendingM.Lock()
	if c.readErr == nil {
		c.readErr = err
	}
	pending := c.pending
	c.pending = map[string]chan mcpReply{}
	c.pendingM.Unlock()
	for _, ch := range pending {
		select {
		case ch <- mcpReply{err: err}:
		default:
		}
	}
}

func (c *Client) removePending(key string) {
	c.pendingM.Lock()
	delete(c.pending, key)
	c.pendingM.Unlock()
}

func (c *Client) Init(ctx context.Context) error {
	_, err := c.Call(ctx, "initialize", map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "hydrare", "version": "0.1.0"}})
	if err != nil {
		return err
	}
	return c.notify(ctx, "notifications/initialized", nil)
}

func (c *Client) nextID() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	return c.next
}

func (c *Client) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.nextID()
	message := map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}
	if c.url != "" {
		return c.callHTTP(ctx, id, message)
	}
	return c.callStdio(ctx, id, message)
}

func (c *Client) notify(ctx context.Context, method string, params any) error {
	message := map[string]any{"jsonrpc": "2.0", "method": method}
	if params != nil {
		message["params"] = params
	}
	if c.url != "" {
		_, err := c.postHTTP(ctx, message, false, nil)
		return err
	}
	raw, err := json.Marshal(message)
	if err != nil {
		return err
	}
	c.writeMu.Lock()
	_, err = c.input.Write(append(raw, '\n'))
	c.writeMu.Unlock()
	if err != nil {
		if detail := c.stderr.Summary(); detail != "" {
			return fmt.Errorf("%w (%s)", err, detail)
		}
	}
	return err
}

func (c *Client) callStdio(ctx context.Context, id int, message map[string]any) (json.RawMessage, error) {
	c.startReader()
	key := fmt.Sprint(id)
	ch := make(chan mcpReply, 1)
	c.pendingM.Lock()
	if c.readErr != nil {
		err := c.readErr
		c.pendingM.Unlock()
		return nil, err
	}
	if c.pending == nil {
		c.pending = map[string]chan mcpReply{}
	}
	c.pending[key] = ch
	c.pendingM.Unlock()
	raw, err := json.Marshal(message)
	if err == nil {
		c.writeMu.Lock()
		_, err = c.input.Write(append(raw, '\n'))
		c.writeMu.Unlock()
	}
	if err != nil {
		c.removePending(key)
		if detail := c.stderr.Summary(); detail != "" {
			return nil, fmt.Errorf("%w (%s)", err, detail)
		}
		return nil, err
	}
	select {
	case reply := <-ch:
		return reply.raw, reply.err
	case <-ctx.Done():
		c.removePending(key)
		return nil, ctx.Err()
	}
}

func (c *Client) callHTTP(ctx context.Context, id int, message map[string]any) (json.RawMessage, error) {
	return c.postHTTP(ctx, message, true, id)
}

func (c *Client) postHTTP(ctx context.Context, message map[string]any, response bool, expectedID any) (json.RawMessage, error) {
	raw, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-03-26")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("MCP transport failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("MCP HTTP %d", resp.StatusCode)
	}
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		c.mu.Lock()
		c.session = sid
		c.mu.Unlock()
	}
	if !response {
		return nil, nil
	}
	decode := func(b []byte) (json.RawMessage, bool, error) {
		var packet struct {
			ID     any             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int
				Message string
			} `json:"error"`
		}
		if err := json.Unmarshal(b, &packet); err != nil {
			return nil, false, err
		}
		if fmt.Sprint(packet.ID) != fmt.Sprint(expectedID) {
			return nil, false, nil
		}
		if packet.Error != nil {
			return nil, true, fmt.Errorf("MCP error %d: %s", packet.Error.Code, packet.Error.Message)
		}
		return packet.Result, true, nil
	}
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		s := bufio.NewScanner(io.LimitReader(resp.Body, 16<<20))
		s.Buffer(make([]byte, 65536), 8<<20)
		var dataLines []string
		eventType := ""
		flushEvent := func() (json.RawMessage, bool, error) {
			if len(dataLines) == 0 {
				eventType = ""
				return nil, false, nil
			}
			payload := strings.TrimSpace(strings.Join(dataLines, "\n"))
			kind := eventType
			dataLines = nil
			eventType = ""
			if payload == "" || payload == "[DONE]" || kind == "ping" {
				return nil, false, nil
			}
			return decode([]byte(payload))
		}
		for s.Scan() {
			line := s.Text()
			if line == "" {
				r, ok, e := flushEvent()
				if ok || e != nil {
					return r, e
				}
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue
			}
			if after, found := strings.CutPrefix(line, "event:"); found {
				eventType = strings.TrimSpace(after)
				continue
			}
			if after, found := strings.CutPrefix(line, "data:"); found {
				dataLines = append(dataLines, strings.TrimPrefix(after, " "))
			}
		}
		if err := s.Err(); err != nil {
			return nil, err
		}
		if r, ok, e := flushEvent(); ok || e != nil {
			return r, e
		}
		return nil, fmt.Errorf("MCP stream ended without result")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (16<<20)+1))
	if err != nil || len(b) > 16<<20 {
		return nil, fmt.Errorf("MCP output too large")
	}
	r, ok, err := decode(b)
	if err == nil && !ok {
		err = fmt.Errorf("MCP response id mismatch")
	}
	return r, err
}
