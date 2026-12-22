package remote

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestSecretSealOpenAndToken(t *testing.T) {
	secret, err := NewSecret()
	if err != nil {
		t.Fatal(err)
	}
	if len(secret.Token()) != 64 || strings.Contains(secret.Token(), secret.Hex()) {
		t.Fatal("token must be a distinct 64-char hash")
	}
	frame, err := secret.Seal([]byte("hello relay"))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := secret.Open(frame)
	if err != nil || string(plain) != "hello relay" {
		t.Fatalf("seal/open mismatch: %q %v", plain, err)
	}
	other, _ := NewSecret()
	if _, err = other.Open(frame); err == nil {
		t.Fatal("a different secret decrypted the frame")
	}
}

func TestRelayForwardsEncryptedFrames(t *testing.T) {
	secret, _ := NewSecret()
	server := httptest.NewServer(NewRelay().Handler())
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	nodeURL, _ := ConnectURL(server.URL, "device-12345678", "node", secret)
	clientURL, _ := ConnectURL(server.URL, "device-12345678", "client", secret)
	node, _, err := websocket.Dial(ctx, nodeURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer node.Close(websocket.StatusNormalClosure, "")
	client, _, err := websocket.Dial(ctx, clientURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close(websocket.StatusNormalClosure, "")

	for _, conn := range []*websocket.Conn{node, client} {
		control, err := readControl(ctx, conn)
		if err != nil || control.Type != "ready" {
			t.Fatalf("pairing did not become ready: %+v %v", control, err)
		}
	}

	request, _ := json.Marshal(Request{JSONRPC: "2.0", ID: json.RawMessage(`"rpc-1"`), Method: "node.info", Params: json.RawMessage(`{}`)})
	frame, _ := secret.Seal(request)
	if err = client.Write(ctx, websocket.MessageBinary, frame); err != nil {
		t.Fatal(err)
	}
	_, received, err := node.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := secret.Open(received)
	if err != nil {
		t.Fatal(err)
	}
	var got Request
	if err = json.Unmarshal(plain, &got); err != nil || got.Method != "node.info" {
		t.Fatalf("relay changed the request: %+v %v", got, err)
	}
	response, _ := json.Marshal(Response{JSONRPC: "2.0", ID: got.ID, Result: json.RawMessage(`{"ok":true}`)})
	reply, _ := secret.Seal(response)
	if err = node.Write(ctx, websocket.MessageBinary, reply); err != nil {
		t.Fatal(err)
	}
	_, received, err = client.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	plain, err = secret.Open(received)
	if err != nil {
		t.Fatal(err)
	}
	var result Response
	if err = json.Unmarshal(plain, &result); err != nil || string(result.Result) != `{"ok":true}` {
		t.Fatalf("relay changed the response: %+v %v", result, err)
	}
}

func readControl(ctx context.Context, conn *websocket.Conn) (Control, error) {
	_, frame, err := conn.Read(ctx)
	if err != nil {
		return Control{}, err
	}
	return decodeControl(frame)
}
