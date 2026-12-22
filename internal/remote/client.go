package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type Client struct {
	conn    *websocket.Conn
	secret  Secret
	device  string
	writeMu sync.Mutex
	mu      sync.Mutex
	next    uint64
	pending map[string]chan Response
	ready   chan struct{}
	closed  chan struct{}
	err     error
	once    sync.Once
}

// ConnectURL builds the relay URL for either role. The token in the URL is a
// hash of the pre-shared secret; the secret itself never reaches the relay.
func ConnectURL(relayURL, device, role string, secret Secret) (string, error) {
	if err := ValidateDevice(device); err != nil {
		return "", err
	}
	if role != "node" && role != "client" {
		return "", fmt.Errorf("role must be node or client")
	}
	u, err := url.Parse(strings.TrimSpace(relayURL))
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	case "ws", "wss":
	default:
		return "", fmt.Errorf("relay URL must be http(s), ws(s)")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/v1/connect"
	} else if !strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/v1/connect") {
		u.Path = path.Join(u.Path, "/v1/connect")
	}
	q := u.Query()
	q.Set("device", device)
	q.Set("role", role)
	q.Set("token", secret.Token())
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func Dial(ctx context.Context, relayURL, device string, secret Secret) (*Client, error) {
	target, err := ConnectURL(relayURL, device, "client", secret)
	if err != nil {
		return nil, err
	}
	conn, _, err := websocket.Dial(ctx, target, &websocket.DialOptions{HTTPHeader: http.Header{"User-Agent": []string{"hydrare-remote/1"}}})
	if err != nil {
		return nil, fmt.Errorf("connect relay: %w", err)
	}
	conn.SetReadLimit(1 << 20)
	c := &Client{
		conn:    conn,
		secret:  secret,
		device:  device,
		pending: map[string]chan Response{},
		ready:   make(chan struct{}),
		closed:  make(chan struct{}),
	}
	go c.readLoop(ctx)
	select {
	case <-c.ready:
		return c, nil
	case <-ctx.Done():
		_ = conn.Close(websocket.StatusGoingAway, "dial cancelled")
		return nil, ctx.Err()
	case <-c.closed:
		_ = conn.Close(websocket.StatusGoingAway, "relay closed")
		return nil, c.failure()
	}
}

func (c *Client) readLoop(ctx context.Context) {
	defer c.shutdown(nil)
	for {
		_, frame, err := c.conn.Read(ctx)
		if err != nil {
			c.shutdown(err)
			return
		}
		if len(frame) == 0 {
			continue
		}
		switch frame[0] {
		case 0:
			control, err := decodeControl(frame)
			if err != nil {
				c.shutdown(err)
				return
			}
			switch control.Type {
			case "ready":
				select {
				case <-c.ready:
				default:
					close(c.ready)
				}
			case "peer_closed":
				c.shutdown(errors.New("device node disconnected"))
				return
			}
		case 1:
			plain, err := c.secret.Open(frame)
			if err != nil {
				c.shutdown(fmt.Errorf("decrypt relay frame: %w", err))
				return
			}
			var response Response
			if err = json.Unmarshal(plain, &response); err != nil {
				c.shutdown(fmt.Errorf("decode relay response: %w", err))
				return
			}
			key := string(response.ID)
			var id string
			if json.Unmarshal(response.ID, &id) == nil {
				key = id
			}
			c.mu.Lock()
			wait := c.pending[key]
			delete(c.pending, key)
			c.mu.Unlock()
			if wait != nil {
				wait <- response
			}
		default:
			c.shutdown(errors.New("unknown relay frame"))
			return
		}
	}
}

func (c *Client) shutdown(err error) {
	c.once.Do(func() {
		c.mu.Lock()
		c.err = err
		for key, wait := range c.pending {
			close(wait)
			delete(c.pending, key)
		}
		c.mu.Unlock()
		close(c.closed)
	})
}

func (c *Client) failure() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return c.err
	}
	return errors.New("relay connection closed")
}

func (c *Client) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	select {
	case <-c.ready:
	case <-c.closed:
		return nil, c.failure()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	c.mu.Lock()
	c.next++
	id := fmt.Sprintf("rpc-%d", c.next)
	wait := make(chan Response, 1)
	c.pending[id] = wait
	c.mu.Unlock()
	request := Request{JSONRPC: "2.0", ID: json.RawMessage(strconvQuote(id)), Method: method, Params: raw}
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	frame, err := c.secret.Seal(encoded)
	if err != nil {
		return nil, err
	}
	c.writeMu.Lock()
	writeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	err = c.conn.Write(writeCtx, websocket.MessageBinary, frame)
	cancel()
	c.writeMu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("send relay request: %w", err)
	}
	select {
	case response, ok := <-wait:
		if !ok {
			return nil, c.failure()
		}
		if response.Error != nil {
			return nil, fmt.Errorf("%s (%d)", response.Error.Message, response.Error.Code)
		}
		return response.Result, nil
	case <-c.closed:
		return nil, c.failure()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *Client) Close() {
	_ = c.conn.Close(websocket.StatusNormalClosure, "")
	c.shutdown(errors.New("client closed"))
}

func strconvQuote(value string) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}
