package device

import (
	"context"
	"embed"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

//go:embed scrcpy/scrcpy-server-v5.2.jar
var scrcpyAssets embed.FS

const (
	scrcpyRemotePath = "/data/local/tmp/hydrare-scrcpy-server.jar"
	scrcpyVersion    = "5.2"
)

var scrcpyPushed sync.Map

type ScreenStream struct {
	Reader  io.ReadCloser
	Control net.Conn
	close   func()
	mu      sync.Mutex
	diag    func() string
}

func (s *ScreenStream) Diagnostics() string {
	if s == nil || s.diag == nil {
		return ""
	}
	return s.diag()
}

func (s *ScreenStream) SendText(text string) error {
	if s == nil || s.Control == nil {
		return failure(409, "实时画面的键盘控制通道尚未就绪")
	}
	data := []byte(text)
	if len(data) <= 300 && isASCIIText(data) {
		packet := make([]byte, 5+len(data))
		packet[0] = 1 // TYPE_INJECT_TEXT
		packet[1] = byte(len(data) >> 24)
		packet[2] = byte(len(data) >> 16)
		packet[3] = byte(len(data) >> 8)
		packet[4] = byte(len(data))
		copy(packet[5:], data)
		return s.writeControl(packet)
	}
	return s.SetClipboard(text, true)
}

func (s *ScreenStream) SetClipboard(text string, paste bool) error {
	if s == nil || s.Control == nil {
		return failure(409, "实时画面的剪贴板通道尚未就绪")
	}
	data := []byte(text)
	packet := make([]byte, 14+len(data))
	packet[0] = 9 // TYPE_SET_CLIPBOARD
	sequence := uint64(time.Now().UnixNano())
	for i := 0; i < 8; i++ {
		packet[1+i] = byte(sequence >> (56 - 8*i))
	}
	if paste {
		packet[9] = 1
	}
	packet[10] = byte(len(data) >> 24)
	packet[11] = byte(len(data) >> 16)
	packet[12] = byte(len(data) >> 8)
	packet[13] = byte(len(data))
	copy(packet[14:], data)
	return s.writeControl(packet)
}

// Touch injects a tap/swipe/long-press directly through scrcpy's control
// channel. This avoids spawning `adb shell input` for every gesture, which is
// the main source of perceived input lag on a wired connection.
func (s *ScreenStream) Touch(action string, x, y, x2, y2, width, height, durationMS int) error {
	if s == nil || s.Control == nil {
		return failure(409, "实时画面的触控通道尚未就绪")
	}
	if width <= 0 || height <= 0 || width > 10000 || height > 10000 {
		return failure(400, "投屏尺寸无效")
	}
	send := func(event byte, px, py int) error {
		packet := make([]byte, 32)
		packet[0] = 2 // TYPE_INJECT_TOUCH_EVENT
		packet[1] = event
		// pointerId, actionButton and buttons stay zero
		putInt32 := func(offset, value int) {
			packet[offset] = byte(value >> 24)
			packet[offset+1] = byte(value >> 16)
			packet[offset+2] = byte(value >> 8)
			packet[offset+3] = byte(value)
		}
		putInt32(10, px)
		putInt32(14, py)
		packet[18] = byte(width >> 8)
		packet[19] = byte(width)
		packet[20] = byte(height >> 8)
		packet[21] = byte(height)
		packet[22] = 0xff
		packet[23] = 0xff
		return s.writeControl(packet)
	}
	switch action {
	case "tap":
		if err := send(0, x, y); err != nil {
			return err
		}
		return send(1, x, y)
	case "long_press":
		if err := send(0, x, y); err != nil {
			return err
		}
		time.Sleep(700 * time.Millisecond)
		return send(1, x, y)
	case "swipe":
		if durationMS <= 0 {
			durationMS = 220
		}
		if durationMS > 3000 {
			durationMS = 3000
		}
		if err := send(0, x, y); err != nil {
			return err
		}
		steps := 8
		stepDelay := time.Duration(durationMS/steps) * time.Millisecond
		for i := 1; i <= steps; i++ {
			time.Sleep(stepDelay)
			px := x + (x2-x)*i/steps
			py := y + (y2-y)*i/steps
			event := byte(2)
			if i == steps {
				event = 1
			}
			if err := send(event, px, py); err != nil {
				return err
			}
		}
		return nil
	default:
		return failure(400, "不支持的触控操作")
	}
}

func (s *ScreenStream) writeControl(packet []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Control == nil {
		return failure(409, "键盘控制通道已关闭")
	}
	_, err := s.Control.Write(packet)
	if err != nil {
		return failure(502, "键盘输入通道写入失败")
	}
	return nil
}

func isASCIIText(data []byte) bool {
	for _, value := range data {
		if value < 0x20 || value > 0x7e {
			return false
		}
	}
	return true
}

func (s *ScreenStream) Close() {
	if s != nil && s.close != nil {
		s.close()
	}
}

// StreamScreen starts scrcpy-server in raw H.264 mode. scrcpy uses Android's
// MediaCodec encoder and is the low-latency path; it is also the same approach
// Android Studio-style mirroring uses. Control remains on the existing ADB
// input endpoint, so this stream is video-only.
func (m *Manager) StreamScreen(parent context.Context, serial string) (*ScreenStream, error) {
	if !serialPattern.MatchString(serial) {
		return nil, failure(400, "设备 serial 格式无效")
	}
	records, err := m.registry.List(parent)
	if err != nil {
		return nil, err
	}
	if _, ok := registeredMap(records)[serial]; !ok {
		return nil, failure(403, "请先登记设备，再打开实时画面")
	}
	binary, err := m.resolve("adb")
	if err != nil {
		return nil, err
	}
	pushCtx, pushCancel := context.WithTimeout(parent, 20*time.Second)
	if err = m.ensureScrcpy(pushCtx, binary, serial); err != nil {
		pushCancel()
		return nil, err
	}
	pushCancel()
	videoPort, err := freePort()
	if err != nil {
		return nil, commandFailure("准备实时画面端口", nil, err)
	}
	controlPort, err := freePort()
	if err != nil {
		return nil, commandFailure("准备键盘通道端口", nil, err)
	}
	scid := int(time.Now().UnixNano()%90000000) + 10000000
	scidHex := fmt.Sprintf("%08x", scid)
	localSocket := "scrcpy_" + scidHex
	serverArgs := []string{
		"CLASSPATH=" + scrcpyRemotePath,
		"app_process", "/", "com.genymobile.scrcpy.Server", scrcpyVersion,
		"tunnel_forward=true", "audio=false", "control=true", "raw_stream=true",
		"video_bit_rate=6000000", "max_fps=60", "max_size=1080", "power_on=true", "stay_awake=true", "cleanup=false",
		fmt.Sprintf("scid=%s", scidHex),
	}
	serverCtx, serverCancel := context.WithCancel(parent)
	server := exec.CommandContext(serverCtx, binary, "-s", serial, "shell", strings.Join(serverArgs, " "))
	var serverLog strings.Builder
	server.Stdout = &serverLog
	server.Stderr = &serverLog
	if err = server.Start(); err != nil {
		serverCancel()
		return nil, commandFailure("启动实时画面", nil, err)
	}
	// adb forward accepts a TCP connection even before the abstract socket is
	// created; wait for scrcpy's LocalServerSocket so the first read receives
	// video rather than EOF from a half-open forward.
	time.Sleep(450 * time.Millisecond)
	cleanup := func() {
		serverCancel()
		if server.Process != nil {
			_ = server.Process.Kill()
		}
		_ = server.Wait()
		_, _ = exec.Command(binary, "-s", serial, "forward", "--remove", fmt.Sprintf("tcp:%d", videoPort)).CombinedOutput()
		_, _ = exec.Command(binary, "-s", serial, "forward", "--remove", fmt.Sprintf("tcp:%d", controlPort)).CombinedOutput()
		// The adb shell wrapper may exit before the app_process server; kill the
		// server by its unique scid so it cannot keep the MediaCodec encoder.
		_, _ = exec.Command(binary, "-s", serial, "shell", "pkill", "-f", fmt.Sprintf("com.genymobile.scrcpy.Server %s .*scid=%s", scrcpyVersion, scidHex)).CombinedOutput()
	}
	stop := false
	defer func() {
		if stop {
			return
		}
		cleanup()
	}()
	forwardCtx, forwardCancel := context.WithTimeout(parent, 8*time.Second)
	videoForward := exec.CommandContext(forwardCtx, binary, "-s", serial, "forward", fmt.Sprintf("tcp:%d", videoPort), "localabstract:"+localSocket)
	videoOutput, videoErr := videoForward.CombinedOutput()
	if videoErr != nil {
		forwardCancel()
		return nil, commandFailure("准备实时画面通道", videoOutput, videoErr)
	}
	controlForward := exec.CommandContext(forwardCtx, binary, "-s", serial, "forward", fmt.Sprintf("tcp:%d", controlPort), "localabstract:"+localSocket)
	controlOutput, controlErr := controlForward.CombinedOutput()
	if controlErr != nil {
		forwardCancel()
		return nil, commandFailure("准备键盘通道", controlOutput, controlErr)
	}
	forwardCancel()
	deadline := time.Now().Add(5 * time.Second)
	var conn net.Conn
	for time.Now().Before(deadline) {
		conn, err = net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", videoPort), 500*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(80 * time.Millisecond)
	}
	if err != nil {
		return nil, commandFailure("连接实时画面", []byte(serverLog.String()), err)
	}
	controlDeadline := time.Now().Add(3 * time.Second)
	var control net.Conn
	for time.Now().Before(controlDeadline) {
		control, err = net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", controlPort), 500*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(60 * time.Millisecond)
	}
	if err != nil {
		control = nil
	}
	stop = true
	var once sync.Once
	return &ScreenStream{Reader: conn, Control: control, diag: func() string { return serverLog.String() }, close: func() {
		once.Do(func() {
			_ = conn.Close()
			if control != nil {
				_ = control.Close()
			}
			cleanup()
		})
	}}, nil
}

func (m *Manager) ensureScrcpy(ctx context.Context, binary, serial string) error {
	if _, ok := scrcpyPushed.Load(serial); ok {
		return nil
	}
	payload, err := scrcpyAssets.ReadFile("scrcpy/scrcpy-server-v5.2.jar")
	if err != nil {
		return failure(500, "内置 scrcpy-server 缺失")
	}
	file, err := os.CreateTemp("", "hydrare-scrcpy-*.jar")
	if err != nil {
		return failure(500, fmt.Sprintf("无法准备 scrcpy-server：%v", err))
	}
	name := file.Name()
	defer os.Remove(name)
	if _, err = file.Write(payload); err != nil {
		_ = file.Close()
		return failure(500, fmt.Sprintf("无法写入 scrcpy-server：%v", err))
	}
	if err = file.Close(); err != nil {
		return failure(500, fmt.Sprintf("无法关闭 scrcpy-server：%v", err))
	}
	output, err := exec.CommandContext(ctx, binary, "-s", serial, "push", name, scrcpyRemotePath).CombinedOutput()
	if err != nil {
		return commandFailure("推送 scrcpy-server", output, err)
	}
	scrcpyPushed.Store(serial, true)
	return nil
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}
