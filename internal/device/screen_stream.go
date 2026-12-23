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
	Reader io.ReadCloser
	close  func()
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
	port, err := freePort()
	if err != nil {
		return nil, commandFailure("准备实时画面端口", nil, err)
	}
	scid := int(time.Now().UnixNano()%90000000) + 10000000
	localSocket := fmt.Sprintf("scrcpy_%08d", scid)
	serverArgs := []string{
		"CLASSPATH=" + scrcpyRemotePath,
		"app_process", "/", "com.genymobile.scrcpy.Server", scrcpyVersion,
		"tunnel_forward=true", "audio=false", "control=false", "raw_stream=true",
		"video_bit_rate=8000000", "max_fps=60", "power_on=false", "cleanup=false",
		fmt.Sprintf("scid=%d", scid),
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
		_, _ = exec.Command(binary, "-s", serial, "forward", "--remove", fmt.Sprintf("tcp:%d", port)).CombinedOutput()
	}
	stop := false
	defer func() {
		if stop {
			return
		}
		cleanup()
	}()
	forwardCtx, forwardCancel := context.WithTimeout(parent, 8*time.Second)
	forward := exec.CommandContext(forwardCtx, binary, "-s", serial, "forward", fmt.Sprintf("tcp:%d", port), "localabstract:"+localSocket)
	forwardOutput, forwardErr := forward.CombinedOutput()
	if forwardErr != nil {
		forwardCancel()
		return nil, commandFailure("准备实时画面通道", forwardOutput, forwardErr)
	}
	forwardCancel()
	deadline := time.Now().Add(5 * time.Second)
	var conn net.Conn
	for time.Now().Before(deadline) {
		conn, err = net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(80 * time.Millisecond)
	}
	if err != nil {
		return nil, commandFailure("连接实时画面", []byte(serverLog.String()), err)
	}
	stop = true
	var once sync.Once
	return &ScreenStream{Reader: conn, close: func() {
		once.Do(func() {
			_ = conn.Close()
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
