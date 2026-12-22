package remote

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestClientCallThroughRelay(t *testing.T) {
	secret, _ := NewSecret()
	server := httptest.NewServer(NewRelay().Handler())
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	nodeURL, _ := ConnectURL(server.URL, "device-client-test", "node", secret)
	node, _, err := websocket.Dial(ctx, nodeURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer node.Close(websocket.StatusNormalClosure, "")
	ready := make(chan error, 1)
	go func() {
		_, err := readControl(ctx, node)
		ready <- err
	}()

	client, err := Dial(ctx, server.URL, "device-client-test", secret)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err = <-ready; err != nil {
		t.Fatal(err)
	}

	go func() {
		_, frame, err := node.Read(ctx)
		if err != nil {
			return
		}
		plain, err := secret.Open(frame)
		if err != nil {
			return
		}
		var request Request
		if json.Unmarshal(plain, &request) != nil {
			return
		}
		response, _ := json.Marshal(Response{JSONRPC: "2.0", ID: request.ID, Result: json.RawMessage(`{"name":"dsh-hydrare-remote"}`)})
		sealed, _ := secret.Seal(response)
		_ = node.Write(ctx, websocket.MessageBinary, sealed)
	}()
	result, err := client.Call(ctx, "node.info", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	var value struct {
		Name string `json:"name"`
	}
	if err = json.Unmarshal(result, &value); err != nil || value.Name != "dsh-hydrare-remote" {
		t.Fatalf("unexpected call result: %s %v", result, err)
	}
}
