package platform

import (
	"testing"

	"hydrare/internal/device"
)

func TestDeviceEnvironmentStaleDetectsMissingProbeAndDeviceChanges(t *testing.T) {
	s := testStore(t)
	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()

	env := defaultDeviceEnvironment("fixture-serial")
	if stale, _ := rt.deviceEnvironmentStale(env, device.Device{Model: "Pixel", SDKLevel: "33", ABI: "arm64"}); !stale {
		t.Fatal("an unregistered environment must be treated as stale")
	}
	env.Status = "ready"
	env.Probe = &device.EnvironmentProbe{Model: "Pixel", SDK: 33, ABI: "arm64"}
	if stale, reason := rt.deviceEnvironmentStale(env, device.Device{Model: "Pixel", SDKLevel: "33", ABI: "arm64"}); stale {
		t.Fatalf("stable environment reported stale: %s", reason)
	}
	if stale, reason := rt.deviceEnvironmentStale(env, device.Device{Model: "Pixel 9", SDKLevel: "33", ABI: "arm64"}); !stale || reason != "机型变化" {
		t.Fatalf("model change not detected: %v %q", stale, reason)
	}
	if stale, reason := rt.deviceEnvironmentStale(env, device.Device{Model: "Pixel", SDKLevel: "34", ABI: "arm64"}); !stale || reason != "SDK 变化" {
		t.Fatalf("SDK change not detected: %v %q", stale, reason)
	}
	if stale, reason := rt.deviceEnvironmentStale(env, device.Device{Model: "Pixel", SDKLevel: "33", ABI: "x86_64"}); !stale || reason != "ABI 变化" {
		t.Fatalf("ABI change not detected: %v %q", stale, reason)
	}
}

func TestProbeFromDeviceCarriesSDKAndIdentity(t *testing.T) {
	probe := device.ProbeFromDevice(device.Device{Model: "Pixel", SDKLevel: "34", ABI: "arm64", AndroidVersion: "14"})
	if probe.SDK != 34 || probe.Model != "Pixel" || probe.ABI != "arm64" || probe.Release != "14" {
		t.Fatalf("fallback probe lost device facts: %+v", probe)
	}
}
