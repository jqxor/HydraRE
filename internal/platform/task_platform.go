package platform

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	TaskPlatformAndroid = "android"
	TaskPlatformWindows = "windows"
	TaskPlatformLinux   = "linux"
	TaskPlatformCTF     = "ctf"
)

func normalizeTaskPlatform(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", TaskPlatformAndroid:
		return TaskPlatformAndroid, nil
	case TaskPlatformWindows:
		return TaskPlatformWindows, nil
	case TaskPlatformLinux:
		return TaskPlatformLinux, nil
	case TaskPlatformCTF:
		return TaskPlatformCTF, nil
	default:
		return "", bad("platform 仅支持 android、windows、linux 或 ctf")
	}
}

func taskPlatform(t Task) string {
	switch strings.ToLower(strings.TrimSpace(t.Platform)) {
	case TaskPlatformWindows:
		return TaskPlatformWindows
	case TaskPlatformLinux:
		return TaskPlatformLinux
	case TaskPlatformCTF:
		return TaskPlatformCTF
	default:
		return TaskPlatformAndroid
	}
}

func taskPlatformLabel(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case TaskPlatformWindows:
		return "Windows"
	case TaskPlatformLinux:
		return "Linux"
	case TaskPlatformCTF:
		return "CTF"
	default:
		return "Android"
	}
}

func taskPlatformSummary(t Task) string {
	switch taskPlatform(t) {
	case TaskPlatformWindows:
		return "Windows 宿主环境（本机 PowerShell）；无需 Android 设备；静态分析使用 Docker 工具容器"
	case TaskPlatformLinux:
		return "Linux 环境（优先 Docker 工具容器，否则 WSL）；无需 Android 设备；静态分析使用 Docker 工具容器"
	case TaskPlatformCTF:
		return "CTF 靶机环境（Docker 工具容器：Web / 逆向 / Pwn / Misc / Crypto）；无需 Android 设备"
	default:
		if t.DeviceSerial != "" {
			return "Android 设备 " + t.DeviceSerial + "；静态分析使用 Docker 工具容器"
		}
		return "Android 设备；静态分析使用 Docker 工具容器"
	}
}

// taskShellBackend selects the shell used by the task agent. Android keeps the
// historical global behavior (Docker toolbox in desktop builds, host otherwise).
// Windows targets execute on the Windows host; Linux targets execute in Docker
// when the toolbox image is ready, otherwise in an available WSL distribution.
func taskShellBackend(t Task, root string) string {
	switch taskPlatform(t) {
	case TaskPlatformWindows:
		return "host"
	case TaskPlatformLinux:
		if runtime.GOOS == "linux" {
			return "host"
		}
		if dockerToolboxImageAvailable(root) {
			return "docker"
		}
		if distro := wslAvailableDistro(); distro != "" {
			return "wsl"
		}
		return "docker"
	case TaskPlatformCTF:
		if dockerToolboxImageAvailable(root) {
			return "docker"
		}
		if runtime.GOOS == "linux" {
			return "host"
		}
		if distro := wslAvailableDistro(); distro != "" {
			return "wsl"
		}
		return "host"
	default:
		return ""
	}
}

func taskPlatformPolicy(t Task, backend string) string {
	platform := taskPlatform(t)
	if platform == TaskPlatformCTF {
		return ctfPlatformPolicy(t, backend)
	}
	var target string
	switch platform {
	case TaskPlatformWindows:
		target = "Windows 目标：动态验证在 Windows 宿主环境执行，不得把 Docker 容器或排他性的 Linux 工具结果当作 Windows 宿主行为。"
	case TaskPlatformLinux:
		target = "Linux 目标：动态验证在 Linux 容器（Docker，或 WSL 回退）中执行，使用 POSIX shell 与 Linux 路径语义。"
	default:
		target = "Android 目标：动态验证在绑定的 Android 设备或模拟器上执行，设备命令只操作绑定 serial。"
	}
	backendLabel := map[string]string{
		"host":   "宿主环境",
		"docker": "Docker 工具容器",
		"wsl":    "WSL Linux 环境",
		"":       "默认工具环境",
	}[backend]
	if backendLabel == "" {
		backendLabel = "默认工具环境"
	}
	lines := []string{
		"\n## 任务平台与执行环境\n",
		"- 平台分类：" + taskPlatformLabel(platform) + "。",
		"- 动态目标环境：" + target,
		"- 当前 shell 后端：" + backendLabel + "。",
		"- 静态分析统一使用 Docker 工具容器（其中包含 jadx、radare2、nmap、YARA、LIEF、pefile、python、REA CLI 与 rea-mcp 等静态分析工具，REA 的 reverse-engineer-anything skill 随默认技能提供）；不要把宿主可执行文件或容器工具结果误记为动态目标证据。\n",
		"- shell 工具支持可选 backend=host|docker|wsl；默认使用当前任务的平台后端，静态分析需要容器工具时显式传 backend=docker，动态验证按目标平台后端执行。\n",
	}
	if t.DeviceSerial == "" && platform != TaskPlatformAndroid {
		lines = append(lines, "- 本任务无需绑定 Android 设备，不得因缺少 Android 设备而阻塞任务，也不得自行切换到未授权设备。\n")
	}
	switch backend {
	case "docker":
		lines = append(lines, "- Shell 命令在 Docker 工具容器内执行，工作区挂载为 /work；命令使用 POSIX shell 与 Linux 路径语义。\n")
	case "wsl":
		lines = append(lines, "- Shell 命令在 WSL Linux 发行版内执行，工作区为 Windows 路径对应的 /mnt 挂载路径；命令使用 POSIX shell 与 Linux 路径语义。\n")
	case "host":
		if platform == TaskPlatformWindows {
			lines = append(lines, "- Shell 命令在 Windows 宿主环境执行，使用 PowerShell 与 Windows 路径语义。\n")
		}
	}
	return strings.Join(lines, "")
}

func dockerToolboxImageAvailable(root string) bool {
	if _, _, _, err := dockerComposeInvocation(root); err != nil {
		return false
	}
	bin, err := exec.LookPath("docker")
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "image", "inspect", "hydrare-toolbox:local")
	cmd.Env = os.Environ()
	_ = cmd.Run()
	return cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 0
}

func wslAvailableDistro() string {
	if value := strings.TrimSpace(os.Getenv("HYDRARE_WSL_DISTRO")); value != "" {
		return value
	}
	if runtime.GOOS != "windows" {
		return ""
	}
	bin, err := exec.LookPath("wsl.exe")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "-l", "-q").Output()
	if err != nil {
		return ""
	}
	names := []string{}
	for _, line := range strings.Split(decodeWSLText(out), "\n") {
		name := strings.TrimSpace(strings.Trim(line, "\r\x00"))
		if name == "" || strings.HasPrefix(strings.ToLower(name), "docker-desktop") {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return ""
	}
	return names[len(names)-1]
}

func decodeWSLText(raw []byte) string {
	if len(raw) >= 2 && (raw[0] == 0xff && raw[1] == 0xfe || raw[1] == 0) {
		start := 0
		if raw[0] == 0xff && raw[1] == 0xfe {
			start = 2
		}
		n := (len(raw) - start) / 2
		codes := make([]uint16, n)
		for i := 0; i < n; i++ {
			codes[i] = binary.LittleEndian.Uint16(raw[start+i*2:])
		}
		return string(utf16.Decode(codes))
	}
	return string(raw)
}
