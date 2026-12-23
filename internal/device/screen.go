package device

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Screenshot returns a PNG of the current device screen for the workbench mirror.
// It is deliberately a polling primitive: it works on every Android version and
// does not require a helper app, while the lower-latency scrcpy video path can be
// added later without changing this API.
func (m *Manager) Screenshot(parent context.Context, serial string) ([]byte, error) {
	if !serialPattern.MatchString(serial) {
		return nil, failure(400, "设备 serial 格式无效")
	}
	ctx, cancel := m.operationContext(parent, 20*time.Second)
	defer cancel()
	records, err := m.registry.List(ctx)
	if err != nil {
		return nil, err
	}
	if _, ok := registeredMap(records)[serial]; !ok {
		return nil, failure(403, "请先登记设备，再读取屏幕")
	}
	binary, err := m.resolve("adb")
	if err != nil {
		return nil, err
	}
	args := []string{"-s", serial, "exec-out", "screencap", "-p"}
	var output []byte
	if runner, ok := m.options.Runner.(interface {
		RunOutput(context.Context, string, int, ...string) ([]byte, error)
	}); ok {
		output, err = runner.RunOutput(ctx, binary, 16<<20, args...)
	} else {
		output, err = m.options.Runner.Run(ctx, binary, args...)
	}
	if err != nil {
		return nil, commandFailure("读取设备屏幕", output, err)
	}
	if len(output) < 8 || string(output[:8]) != "\x89PNG\r\n\x1a\n" {
		return nil, failure(502, "设备返回的屏幕不是有效 PNG")
	}
	return output, nil
}

// Input injects a bounded tap/swipe/key/text through adb shell input.
func (m *Manager) Input(parent context.Context, serial, action string, x, y, x2, y2, duration int, text string) error {
	if !serialPattern.MatchString(serial) {
		return failure(400, "设备 serial 格式无效")
	}
	action = strings.ToLower(strings.TrimSpace(action))
	switch action {
	case "tap", "long_press", "swipe", "back", "home", "app_switch", "enter", "text", "backspace", "power", "volume_up", "volume_down", "rotate":
	default:
		return failure(400, "不支持的投屏操作")
	}
	if x < 0 || y < 0 || x > 100000 || y > 100000 || x2 < 0 || y2 < 0 || x2 > 100000 || y2 > 100000 {
		return failure(400, "坐标超出范围")
	}
	if len([]rune(text)) > 2000 || strings.ContainsAny(text, "\x00\r\n") {
		return failure(400, "输入文本无效")
	}
	if duration <= 0 {
		duration = 300
	}
	if duration > 5000 {
		duration = 5000
	}
	ctx, cancel := m.operationContext(parent, 10*time.Second)
	defer cancel()
	records, err := m.registry.List(ctx)
	if err != nil {
		return err
	}
	if _, ok := registeredMap(records)[serial]; !ok {
		return failure(403, "请先登记设备，再执行投屏操作")
	}
	binary, err := m.resolve("adb")
	if err != nil {
		return err
	}
	var args []string
	if action == "rotate" {
		current := 0
		if value, err := m.adb(ctx, binary, serial, "shell", "settings", "get", "system", "user_rotation"); err == nil {
			if parsed, parseErr := strconv.Atoi(strings.TrimSpace(string(value))); parseErr == nil && parsed >= 0 && parsed <= 3 {
				current = parsed
			}
		}
		next := (current + 1) % 4
		if _, err = m.adb(ctx, binary, serial, "shell", "settings", "put", "system", "accelerometer_rotation", "0"); err != nil {
			return commandFailure("关闭自动旋转", nil, err)
		}
		if _, err = m.adb(ctx, binary, serial, "shell", "settings", "put", "system", "user_rotation", fmt.Sprint(next)); err != nil {
			return commandFailure("旋转设备屏幕", nil, err)
		}
		return nil
	}
	switch action {
	case "tap":
		args = []string{"shell", "input", "tap", fmt.Sprint(x), fmt.Sprint(y)}
	case "long_press":
		args = []string{"shell", "input", "swipe", fmt.Sprint(x), fmt.Sprint(y), fmt.Sprint(x), fmt.Sprint(y), "800"}
	case "swipe":
		args = []string{"shell", "input", "swipe", fmt.Sprint(x), fmt.Sprint(y), fmt.Sprint(x2), fmt.Sprint(y2), fmt.Sprint(duration)}
	case "back":
		args = []string{"shell", "input", "keyevent", "KEYCODE_BACK"}
	case "home":
		args = []string{"shell", "input", "keyevent", "KEYCODE_HOME"}
	case "app_switch":
		args = []string{"shell", "input", "keyevent", "KEYCODE_APP_SWITCH"}
	case "enter":
		args = []string{"shell", "input", "keyevent", "KEYCODE_ENTER"}
	case "backspace":
		args = []string{"shell", "input", "keyevent", "KEYCODE_DEL"}
	case "power":
		args = []string{"shell", "input", "keyevent", "KEYCODE_POWER"}
	case "volume_up":
		args = []string{"shell", "input", "keyevent", "KEYCODE_VOLUME_UP"}
	case "volume_down":
		args = []string{"shell", "input", "keyevent", "KEYCODE_VOLUME_DOWN"}
	case "text":
		args = []string{"shell", "input", "text", strings.ReplaceAll(text, " ", "%s")}
	}
	output, err := m.adb(ctx, binary, serial, args...)
	if err != nil {
		return commandFailure("执行投屏操作", output, err)
	}
	return nil
}
