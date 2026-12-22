package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"hydrare/internal/remote"
)

func main() {
	relay := flag.String("relay", "", "relay base URL, for example https://relay.example.com")
	device := flag.String("device", "", "device id (8-64 letters, digits, _ or -)")
	secretHex := flag.String("secret", "", "64 hex character pre-shared secret")
	method := flag.String("method", "node.info", "RPC method")
	params := flag.String("params", "{}", "RPC params as JSON")
	pair := flag.Bool("pair", false, "generate a new device/secret pair and print node configuration")
	timeout := flag.Duration("timeout", 5*time.Minute, "RPC timeout")
	flag.Parse()

	if *pair {
		secret, err := remote.NewSecret()
		if err != nil {
			fail(err)
		}
		id := *device
		if id == "" {
			var raw [8]byte
			if _, err = rand.Read(raw[:]); err != nil {
				fail(err)
			}
			id = "dev-" + hex.EncodeToString(raw[:])
		}
		if err := remote.ValidateDevice(id); err != nil {
			fail(err)
		}
		nodeURL := ""
		if *relay != "" {
			nodeURL, _ = remote.ConnectURL(*relay, id, "node", secret)
		}
		out := map[string]string{
			"device": id, "secret": secret.Hex(), "token": secret.Token(),
			"relay": *relay, "node_url": nodeURL,
		}
		raw, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(raw))
		return
	}
	if *relay == "" || *device == "" || *secretHex == "" {
		fail(fmt.Errorf("-relay, -device and -secret are required (or use -pair)"))
	}
	secret, err := remote.ParseSecret(*secretHex)
	if err != nil {
		fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	client, err := remote.Dial(ctx, *relay, *device, secret)
	if err != nil {
		fail(err)
	}
	defer client.Close()
	var body any
	if err := json.Unmarshal([]byte(*params), &body); err != nil {
		fail(fmt.Errorf("params is not valid JSON: %w", err))
	}
	result, err := client.Call(ctx, *method, body)
	if err != nil {
		fail(err)
	}
	fmt.Println(string(result))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
