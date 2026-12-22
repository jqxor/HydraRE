// Package remote implements the HydraRe relay and its encrypted device RPC.
//
// The relay is intentionally opaque: it pairs a node and a client by device id
// and token hash, then forwards WebSocket frames. The endpoints encrypt every
// RPC frame with a pre-shared AES-256-GCM key, so the relay never sees commands,
// output, credentials or device facts.
package remote

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type relayTunnel struct {
	device, token string
	node, client  *websocket.Conn
	readySent     bool
}

type Relay struct {
	mu       sync.Mutex
	tunnels  map[string]*relayTunnel
	upgrader websocket.AcceptOptions
}

func NewRelay() *Relay {
	return &Relay{
		tunnels:  map[string]*relayTunnel{},
		upgrader: websocket.AcceptOptions{OriginPatterns: []string{"*"}},
	}
}

func (r *Relay) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"hydrare-relay"}`))
	})
	mux.HandleFunc("GET /v1/connect", r.connect)
	return mux
}

func (r *Relay) connect(w http.ResponseWriter, req *http.Request) {
	device := strings.TrimSpace(req.URL.Query().Get("device"))
	role := strings.TrimSpace(req.URL.Query().Get("role"))
	token := strings.ToLower(strings.TrimSpace(req.URL.Query().Get("token")))
	if err := ValidateDevice(device); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if role != "node" && role != "client" {
		http.Error(w, "role must be node or client", http.StatusBadRequest)
		return
	}
	if err := ValidateToken(token); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	conn, err := websocket.Accept(w, req, &r.upgrader)
	if err != nil {
		return
	}
	conn.SetReadLimit(1 << 20)
	if _, err := r.attach(device, token, role, conn); err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, err.Error())
		return
	}
	if r.ready(device) {
		r.sendReady(device)
	}
	r.pump(req.Context(), device, role, conn)
}

func (r *Relay) attach(device, token, role string, conn *websocket.Conn) (*relayTunnel, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	tunnel := r.tunnels[device]
	if tunnel == nil {
		tunnel = &relayTunnel{device: device, token: token}
		r.tunnels[device] = tunnel
	}
	if tunnel.token != token {
		return nil, errors.New("device token does not match")
	}
	if role == "node" {
		if tunnel.node != nil {
			return nil, errors.New("a node is already connected for this device")
		}
		tunnel.node = conn
	} else {
		if tunnel.client != nil {
			return nil, errors.New("a client is already connected for this device")
		}
		tunnel.client = conn
	}
	return tunnel, nil
}

func (r *Relay) peer(device, role string) *websocket.Conn {
	r.mu.Lock()
	defer r.mu.Unlock()
	tunnel := r.tunnels[device]
	if tunnel == nil {
		return nil
	}
	if role == "node" {
		return tunnel.client
	}
	return tunnel.node
}

func (r *Relay) ready(device string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	tunnel := r.tunnels[device]
	return tunnel != nil && tunnel.node != nil && tunnel.client != nil
}

func (r *Relay) sendReady(device string) {
	r.mu.Lock()
	tunnel := r.tunnels[device]
	if tunnel == nil || tunnel.readySent || tunnel.node == nil || tunnel.client == nil {
		r.mu.Unlock()
		return
	}
	tunnel.readySent = true
	node, client := tunnel.node, tunnel.client
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	frame, _ := encodeControl(Control{Type: "ready", Device: tunnel.device})
	_ = node.Write(ctx, websocket.MessageText, frame)
	_ = client.Write(ctx, websocket.MessageText, frame)
}

func (r *Relay) pump(ctx context.Context, device, role string, conn *websocket.Conn) {
	defer r.detach(device, role, conn)
	for {
		typ, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		peer := r.peer(device, role)
		if peer == nil {
			continue
		}
		if err = peer.Write(ctx, typ, data); err != nil {
			return
		}
	}
}

func (r *Relay) detach(device, role string, conn *websocket.Conn) {
	r.mu.Lock()
	tunnel := r.tunnels[device]
	if tunnel == nil {
		r.mu.Unlock()
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return
	}
	peer := (*websocket.Conn)(nil)
	if role == "node" && tunnel.node == conn {
		tunnel.node = nil
		peer = tunnel.client
	}
	if role == "client" && tunnel.client == conn {
		tunnel.client = nil
		peer = tunnel.node
	}
	if tunnel.node == nil && tunnel.client == nil {
		delete(r.tunnels, device)
	}
	r.mu.Unlock()
	_ = conn.Close(websocket.StatusNormalClosure, "")
	if peer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if frame, err := encodeControl(Control{Type: "peer_closed", Device: device}); err == nil {
			_ = peer.Write(ctx, websocket.MessageText, frame)
		}
		cancel()
		_ = peer.Close(websocket.StatusGoingAway, "peer disconnected")
	}
}

// Serve runs the relay until ctx is cancelled. Without cert/key it serves plain
// HTTP, which is appropriate behind a TLS-terminating reverse proxy; pass both
// files to terminate TLS in-process.
func Serve(ctx context.Context, addr, certFile, keyFile string) error {
	relay := NewRelay()
	server := &http.Server{Addr: addr, Handler: relay.Handler(), ReadHeaderTimeout: 10 * time.Second}
	done := make(chan error, 1)
	go func() {
		var err error
		if certFile != "" && keyFile != "" {
			err = server.ListenAndServeTLS(certFile, keyFile)
		} else {
			err = server.ListenAndServe()
		}
		done <- err
	}()
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
		return nil
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("relay: %w", err)
	}
}
