package platform

import (
	"context"
	"testing"
)

func TestTaskPlatformValidationDefaultsAndDeviceRules(t *testing.T) {
	s := testStore(t)
	p := testProject(t, s)
	provider := saveTestProvider(t, s, unreachableProviderURL, "")
	selection := ExecutionSelection{ProviderID: provider.ID, TimeoutSeconds: 30}

	if _, err := normalizeTaskPlatform("macos"); err == nil {
		t.Fatal("unsupported platform accepted")
	}
	if platform, err := normalizeTaskPlatform(""); err != nil || platform != TaskPlatformAndroid {
		t.Fatalf("empty platform should default to android, got %q err=%v", platform, err)
	}
	if got := taskPlatform(Task{}); got != TaskPlatformAndroid {
		t.Fatalf("legacy tasks without platform must remain Android, got %q", got)
	}

	if _, err := s.CreateTaskWithOptions(p.ID, "Android 无设备", "backend", "https://api.hydrare.test/orders", "验证", TaskOptions{Platform: "android", Mode: "native", Runtime: selection}); err == nil {
		t.Fatal("Android task without a registered device must be rejected")
	}

	for _, platform := range []string{TaskPlatformWindows, TaskPlatformLinux} {
		task, err := s.CreateTaskWithOptions(p.ID, platform+" 任务", "backend", "https://api.hydrare.test/orders", "验证", TaskOptions{Platform: platform, Mode: "native", Runtime: selection})
		if err != nil {
			t.Fatalf("%s task without Android device failed: %v", platform, err)
		}
		if task.Platform != platform {
			t.Fatalf("platform not persisted: want %q got %q", platform, task.Platform)
		}
		if task.DeviceSerial != "" {
			t.Fatalf("%s task should not bind an Android device: %q", platform, task.DeviceSerial)
		}
		if task.DeviceTraffic {
			t.Fatalf("%s task should not enable Android device traffic", platform)
		}
		if task.Login == nil || task.Login.Mode != "skip" {
			t.Fatalf("%s task should force skip login preparation: %+v", platform, task.Login)
		}
		if task.HTTPSMode != "opaque" {
			t.Fatalf("%s task should default to opaque capture mode, got %q", platform, task.HTTPSMode)
		}
		if _, err = s.Action(task.ID, "start"); err != nil {
			t.Fatalf("%s task should enqueue without Android device: %v", platform, err)
		}
	}

	if _, err := s.CreateTaskWithOptions(p.ID, "Windows 安装登录", "backend", "https://api.hydrare.test/orders", "验证", TaskOptions{Platform: TaskPlatformWindows, Mode: "native", LoginMode: "install", Runtime: selection}); err == nil {
		t.Fatal("non-Android task accepted Android manual login preparation")
	}

	windows, err := s.CreateTaskWithOptions(p.ID, "Windows 预检", "backend", "https://api.hydrare.test/orders", "验证", TaskOptions{Platform: TaskPlatformWindows, Mode: "native", Runtime: selection})
	if err != nil {
		t.Fatal(err)
	}
	rt := NewRuntimeIntegration(s, "fake")
	defer rt.Close()
	report, err := rt.TaskPreflight(context.Background(), windows.ID)
	if err != nil {
		t.Fatal(err)
	}
	if report.Platform != TaskPlatformWindows || report.DeviceRequired {
		t.Fatalf("Windows preflight must not require an Android device: %+v", report)
	}
	deviceReady := false
	for _, item := range report.Items {
		if item.ID == "device" && item.Status == "ready" {
			deviceReady = true
		}
		if item.ID == "device" && item.Status == "blocked" {
			t.Fatalf("Windows preflight blocked on Android device: %+v", item)
		}
	}
	if !deviceReady {
		t.Fatalf("Windows preflight missing ready execution environment item: %+v", report.Items)
	}
	if got := taskShellBackend(windows, s.Root); got != "host" {
		t.Fatalf("Windows task shell backend should be host, got %q", got)
	}
}
