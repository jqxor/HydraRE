package device

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type transportRunner struct {
	serials map[string]string // transport serial -> props output
	order   []string
}

func (r *transportRunner) Run(_ context.Context, _ string, args ...string) ([]byte, error) {
	key := strings.Join(args, " ")
	if key == "devices -l" {
		var out strings.Builder
		out.WriteString("List of devices attached\n")
		for _, serial := range r.order {
			fmt.Fprintf(&out, "%s device product:PHK110 model:PHK110 device:OP5913L1\n", serial)
		}
		return []byte(out.String()), nil
	}
	if len(args) < 3 || args[0] != "-s" {
		return nil, fmt.Errorf("unexpected command: %s", key)
	}
	serial := args[1]
	command := strings.Join(args[2:], " ")
	switch command {
	case "shell getprop":
		return []byte(r.serials[serial]), nil
	case "shell id":
		return []byte("uid=2000(shell) gid=2000(shell)\n"), nil
	default:
		return nil, fmt.Errorf("unexpected command: %s %s", serial, command)
	}
}

func phoneProps(serialno, model string) string {
	return fmt.Sprintf("[ro.serialno]: [%s]\n[ro.boot.serialno]: [%s]\n[ro.product.model]: [%s]\n[ro.build.version.release]: [16]\n[ro.build.version.sdk]: [36]\n[ro.product.cpu.abi]: [arm64-v8a]\n", serialno, serialno, model)
}

func TestInventoryDeduplicatesSamePhoneAcrossTransports(t *testing.T) {
	runner := &transportRunner{
		order: []string{"192.168.100.101:5555", "b527edbe"},
		serials: map[string]string{
			"192.168.100.101:5555": phoneProps("b527edbe", "PHK110"),
			"b527edbe":             phoneProps("b527edbe", "PHK110"),
		},
	}
	registry := &memoryRegistry{devices: map[string]Device{
		"192.168.100.101:5555": {Serial: "192.168.100.101:5555", Platform: "android", Model: "PHK110", DeviceName: "PHK110", AndroidVersion: "16", SDKLevel: "36", ABI: "arm64-v8a", Registered: true},
		"b527edbe":             {Serial: "b527edbe", Platform: "android", Model: "PHK110", DeviceName: "PHK110", AndroidVersion: "16", SDKLevel: "36", ABI: "arm64-v8a", Registered: true},
	}}
	m := NewManager(registry, Options{Runner: runner, Resolver: func(tool, configured string) (string, error) { return "fake-" + tool, nil }})
	t.Cleanup(func() { m.Close() })
	inventory, err := m.Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Devices) != 1 {
		t.Fatalf("expected one device per phone fingerprint, got %+v", inventory.Devices)
	}
	got := inventory.Devices[0]
	if got.Serial != "b527edbe" || got.Fingerprint != "b527edbe" || !got.Registered || got.State != "online" {
		t.Fatalf("unexpected canonical device: %+v", got)
	}
	registry.mu.Lock()
	saved := registry.devices["b527edbe"]
	registry.mu.Unlock()
	if saved.Fingerprint != "b527edbe" {
		t.Fatalf("fingerprint not persisted to registry: %+v", saved)
	}
}

func TestInventoryLinksLegacyOfflineWirelessTransportByModelAndFingerprint(t *testing.T) {
	runner := &transportRunner{
		order: []string{"b527edbe"},
		serials: map[string]string{
			"b527edbe": phoneProps("b527edbe", "PHK110"),
		},
	}
	registry := &memoryRegistry{devices: map[string]Device{
		"192.168.100.101:5555": {Serial: "192.168.100.101:5555", Platform: "android", Model: "PHK110", DeviceName: "PHK110", AndroidVersion: "16", SDKLevel: "36", ABI: "arm64-v8a", Registered: true},
		"b527edbe":             {Serial: "b527edbe", Platform: "android", Model: "PHK110", DeviceName: "PHK110", AndroidVersion: "16", SDKLevel: "36", ABI: "arm64-v8a", Registered: true},
	}}
	m := NewManager(registry, Options{Runner: runner, Resolver: func(tool, configured string) (string, error) { return "fake-" + tool, nil }})
	t.Cleanup(func() { m.Close() })
	inventory, err := m.Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Devices) != 1 || inventory.Devices[0].Serial != "b527edbe" || inventory.Devices[0].State != "online" {
		t.Fatalf("legacy wireless alias was not merged: %+v", inventory.Devices)
	}
	registry.mu.Lock()
	legacy := registry.devices["192.168.100.101:5555"]
	registry.mu.Unlock()
	if legacy.Fingerprint != "b527edbe" {
		t.Fatalf("legacy alias fingerprint was not persisted: %+v", legacy)
	}
}

func TestInventoryKeepsDifferentPhonesOfSameModelSeparate(t *testing.T) {
	runner := &transportRunner{
		order: []string{"serial-a", "serial-b"},
		serials: map[string]string{
			"serial-a": phoneProps("serial-a", "PHK110"),
			"serial-b": phoneProps("serial-b", "PHK110"),
		},
	}
	registry := &memoryRegistry{devices: map[string]Device{}}
	m := NewManager(registry, Options{Runner: runner, Resolver: func(tool, configured string) (string, error) { return "fake-" + tool, nil }})
	t.Cleanup(func() { m.Close() })
	inventory, err := m.Inventory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Devices) != 2 {
		t.Fatalf("different phone fingerprints were merged: %+v", inventory.Devices)
	}
}

func TestHardwareFingerprintRejectsPlaceholdersAndFallsBack(t *testing.T) {
	if got := hardwareFingerprint(map[string]string{"ro.serialno": "unknown", "ro.boot.serialno": "boot-serial"}); got != "boot-serial" {
		t.Fatalf("expected boot serial fallback, got %q", got)
	}
	if got := hardwareFingerprint(map[string]string{"ro.serialno": "0123456789ABCDEF"}); got != "" {
		t.Fatalf("placeholder serial accepted: %q", got)
	}
	if !isNetworkSerial("192.168.100.101:5555") || isNetworkSerial("b527edbe") {
		t.Fatal("network transport detection failed")
	}
}
