package device

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// EnvironmentProbe is the device environment registered by the companion APK.
// It is intentionally limited to public build/package facts; root, CA and VPN
// state remain owned by the host's deterministic environment preparation.
type EnvironmentProbe struct {
	Package      string `json:"package"`
	SDK          int    `json:"sdk"`
	Release      string `json:"release"`
	Model        string `json:"model"`
	Manufacturer string `json:"manufacturer"`
	Device       string `json:"device"`
	Fingerprint  string `json:"fingerprint"`
	ABI          string `json:"abi"`
	UID          int    `json:"uid"`
	VersionCode  int64  `json:"versionCode"`
	CapturedAt   string `json:"captured_at,omitempty"`
}

// ProbeEnvironment asks the installed companion to report the live device
// environment. A stale or missing companion fails explicitly; callers can
// fall back to ADB Describe rather than blocking the task.
func (l *Lab) ProbeEnvironment(ctx context.Context) (EnvironmentProbe, error) {
	var out EnvironmentProbe
	path, err := l.CompanionPath(ctx)
	if err != nil {
		return out, err
	}
	raw, err := l.commandOutput(ctx, 64<<10, "shell", "CLASSPATH="+path, "app_process", "/system/bin", "--nice-name=hydrare-env-probe", "com.hydrare.capture.EnvironmentProbe")
	if err != nil {
		return out, err
	}
	found := false
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "hydrare_env=") {
			continue
		}
		if found {
			return out, fmt.Errorf("重复的设备环境响应")
		}
		found = true
		if err = json.Unmarshal([]byte(strings.TrimPrefix(line, "hydrare_env=")), &out); err != nil {
			return out, err
		}
	}
	if !found {
		return out, fmt.Errorf("设备助手未返回环境信息")
	}
	if out.Package != CompanionPackage || out.SDK <= 0 || len(out.Model) > 512 || len(out.Fingerprint) > 2048 || len(out.ABI) > 64 {
		return out, fmt.Errorf("设备环境响应无效")
	}
	out.CapturedAt = time.Now().Format(time.RFC3339)
	return out, nil
}

// ProbeFromDevice builds the same shape from ADB when the companion is too old
// to answer, so a missing optional probe never blocks task preparation.
func ProbeFromDevice(d Device) EnvironmentProbe {
	sdk, _ := strconv.Atoi(strings.TrimSpace(d.SDKLevel))
	return EnvironmentProbe{
		Package:    CompanionPackage,
		SDK:        sdk,
		Model:      d.Model,
		ABI:        d.ABI,
		Release:    d.AndroidVersion,
		CapturedAt: time.Now().Format(time.RFC3339),
	}
}
