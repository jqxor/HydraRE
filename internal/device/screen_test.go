package device

import (
	"context"
	"strings"
	"testing"
)

type screenRunner struct {
	base  *fakeRunner
	calls []string
}

var pngFixture = append([]byte("\x89PNG\r\n\x1a\n"), []byte("synthetic-png")...)

func (s *screenRunner) Run(ctx context.Context, binary string, args ...string) ([]byte, error) {
	key := strings.Join(args, " ")
	s.calls = append(s.calls, key)
	switch {
	case strings.Contains(key, "exec-out screencap -p"):
		return pngFixture, nil
	case strings.Contains(key, "shell input"):
		return []byte(""), nil
	}
	return s.base.Run(ctx, binary, args...)
}

func (s *screenRunner) RunOutput(ctx context.Context, binary string, _ int, args ...string) ([]byte, error) {
	return s.Run(ctx, binary, args...)
}

func TestScreenshotAndInputUseRegisteredDevice(t *testing.T) {
	m, base, _, _ := setup(t)
	runner := &screenRunner{base: base}
	m.options.Runner = runner
	png, err := m.Screenshot(context.Background(), base.serial)
	if err != nil || string(png) != string(pngFixture) {
		t.Fatalf("screenshot = %q, %v", png, err)
	}
	if err = m.Input(context.Background(), base.serial, "tap", 100, 200, 0, 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	if err = m.Input(context.Background(), base.serial, "text", 0, 0, 0, 0, 0, "hello world"); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) < 3 || !strings.Contains(runner.calls[1], "shell input tap 100 200") || !strings.Contains(runner.calls[2], "shell input text hello%sworld") {
		t.Fatalf("unexpected input calls: %v", runner.calls)
	}
}

func TestScreenshotRejectsUnknownDevice(t *testing.T) {
	m, _, _, _ := setup(t)
	if _, err := m.Screenshot(context.Background(), "emulator-9999"); errorStatus(err) != 403 {
		t.Fatalf("unregistered screenshot status = %d", errorStatus(err))
	}
}
