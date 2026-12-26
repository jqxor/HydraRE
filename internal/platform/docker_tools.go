package platform

import (
	"context"
	"fmt"
	"hydrare/internal/host"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// dockerToolboxEnabled is deliberately explicit: a desktop install must never
// fall back to tools found in the project or data directory.
func dockerToolboxEnabled() bool {
	return os.Getenv("HYDRARE_DOCKER_TOOLBOX") == "1"
}

func dockerToolboxCompose(root string) string {
	if value := strings.TrimSpace(os.Getenv("HYDRARE_TOOLBOX_COMPOSE")); value != "" {
		return value
	}
	for _, candidate := range []string{
		filepath.Join(root, "docker", "toolbox", "compose.yml"),
		filepath.Join(filepath.Dir(root), "docker", "toolbox", "compose.yml"),
	} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func dockerToolboxCommand(ctx context.Context, root, script string) ([]byte, error) {
	bin, prefix, compose, err := dockerComposeInvocation(root)
	if err != nil {
		return nil, err
	}
	args := append(prefix, "-f", compose, "run", "--rm", "-T", "toolbox", script)
	job, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(job, bin, args...)
	cmd.Dir = root
	cmd.Env = append(host.SystemEnvironment(os.Environ()), "HYDRARE_WORKSPACE="+root)
	out, err := cmd.CombinedOutput()
	if job.Err() == context.DeadlineExceeded {
		return out, fmt.Errorf("Docker 工具检测超时")
	}
	if err != nil {
		text := strings.TrimSpace(string(out))
		if len(text) > 500 {
			text = text[len(text)-500:]
		}
		if text == "" {
			text = err.Error()
		}
		return out, fmt.Errorf("Docker 工具容器不可用：%s", text)
	}
	return out, nil
}

func dockerComposeInvocation(root string) (string, []string, string, error) {
	compose := dockerToolboxCompose(root)
	if compose == "" {
		return "", nil, "", fmt.Errorf("Docker 工具环境未安装：找不到 docker/toolbox/compose.yml")
	}
	bin, err := exec.LookPath("docker-compose")
	prefix := []string{}
	if err != nil {
		bin, err = exec.LookPath("docker")
		if err != nil {
			return "", nil, "", fmt.Errorf("Docker 工具环境不可用：%w", err)
		}
		prefix = []string{"compose"}
	}
	return bin, prefix, compose, nil
}

type ToolboxState struct {
	Configured bool   `json:"configured"`
	Running    bool   `json:"running"`
	Image      string `json:"image"`
	Error      string `json:"error,omitempty"`
}

func inspectToolbox(ctx context.Context, root string) ToolboxState {
	state := ToolboxState{Image: "hydrare-toolbox:local"}
	if _, _, _, err := dockerComposeInvocation(root); err != nil {
		state.Error = err.Error()
		return state
	}
	bin, err := exec.LookPath("docker")
	if err != nil {
		state.Error = "Docker 工具环境不可用：" + err.Error()
		return state
	}
	inspect := exec.CommandContext(ctx, bin, "image", "inspect", "hydrare-toolbox:local")
	inspect.Env = host.SystemEnvironment(os.Environ())
	state.Configured = inspect.Run() == nil
	ps := exec.CommandContext(ctx, bin, "ps", "-q", "--filter", "name=hydrare-toolbox-toolbox")
	ps.Env = host.SystemEnvironment(os.Environ())
	out, _ := ps.Output()
	state.Running = strings.TrimSpace(string(out)) != ""
	return state
}

func toolboxAction(ctx context.Context, root string, args ...string) (string, error) {
	bin, prefix, compose, err := dockerComposeInvocation(root)
	if err != nil {
		return "", err
	}
	job, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(job, bin, append(prefix, append([]string{"-f", compose}, args...)...)...)
	cmd.Dir = root
	cmd.Env = append(host.SystemEnvironment(os.Environ()), "HYDRARE_WORKSPACE="+root)
	out, err := cmd.CombinedOutput()
	if job.Err() == context.DeadlineExceeded {
		return string(out), fmt.Errorf("Docker 工具环境操作超时")
	}
	if err != nil {
		text := strings.TrimSpace(string(out))
		if len(text) > 1200 {
			text = text[len(text)-1200:]
		}
		if text == "" {
			text = err.Error()
		}
		return string(out), fmt.Errorf("Docker 工具环境操作失败：%s", text)
	}
	return string(out), nil
}

func configureToolbox(ctx context.Context, root string) (ToolboxState, error) {
	_, err := toolboxAction(ctx, root, "build")
	if err != nil {
		return inspectToolbox(ctx, root), err
	}
	return inspectToolbox(ctx, root), nil
}

func startToolbox(ctx context.Context, root string) (ToolboxState, error) {
	if _, err := toolboxAction(ctx, root, "up", "-d", "toolbox"); err != nil {
		return inspectToolbox(ctx, root), err
	}
	return inspectToolbox(ctx, root), nil
}

// dockerToolVersions runs one bounded container command and reports the same
// tool set as the legacy host probe. No host PATH lookup is involved.
func dockerToolVersions(ctx context.Context, root string) []versionCheck {
	script := `for tool in jadx apktool dexdump strings frida sqlmap nuclei adb aapt aapt2 apksigner apkanalyzer r2 pentest-mcp rust_ASC jadx-mcp rea ctf-mcp java; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    printf '%s|missing|未找到可用工具\n' "$tool"
    continue
  fi
  case "$tool" in
    jadx) v=$(jadx --version 2>&1 | head -1) ;;
    apktool) v=$(apktool --version 2>&1 | head -1) ;;
    dexdump) v="已发现，未核验版本" ;;
    strings) v=$(strings --version 2>&1 | head -1) ;;
    frida) v=$(frida --version 2>&1 | head -1) ;;
    sqlmap) v=$(sqlmap --version 2>&1 | head -1) ;;
    nuclei) v=$(nuclei -version 2>&1 | sed -r 's/\x1B\[[0-9;]*[mK]//g' | head -1) ;;
    adb) v=$(adb version 2>&1 | sed -n '2p') ;;
    aapt) v=$(aapt version 2>&1 | head -1) ;;
    aapt2) v=$(aapt2 version 2>&1 | head -1) ;;
    apksigner) v=$(apksigner version 2>&1 | head -1) ;;
    apkanalyzer) v="已发现，未核验版本" ;;
    r2) v=$(r2 -v 2>&1 | head -1) ;;
    pentest-mcp) v="MCP server" ;;
    rust_ASC) v="ASC MCP server" ;;
    jadx-mcp) v="JADX MCP server" ;;
    rea) v=$(rea --version 2>&1 | head -1) ;;
    ctf-mcp) v="CTF MCP server" ;;
    java) v=$(java -version 2>&1 | head -1) ;;
  esac
  [ -n "$v" ] || v="已发现，未核验版本"
  printf '%s|available|%s\n' "$tool" "$v"
done`
	out, err := dockerToolboxCommand(ctx, root, script)
	if err != nil {
		rows := make([]versionCheck, 0, len(dockerToolNames))
		for _, item := range dockerToolNames {
			rows = append(rows, versionCheck{Name: item.name, Result: "Docker 不可用", Source: "docker"})
		}
		_ = err
		return rows
	}
	seen := map[string]versionCheck{}
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "|", 3)
		if len(parts) != 3 {
			continue
		}
		result := strings.TrimSpace(parts[2])
		if strings.Contains(strings.ToLower(parts[0]), "sqlmap") && strings.Contains(result, "outdated") {
			continue
		}
		if result == "" {
			result = "已发现，未核验版本"
		}
		seen[parts[0]] = versionCheck{Name: dockerToolDisplayName(parts[0]), Result: result, Source: "docker"}
	}
	rows := make([]versionCheck, 0, len(dockerToolNames))
	for _, item := range dockerToolNames {
		if row, ok := seen[item.id]; ok {
			rows = append(rows, row)
			continue
		}
		rows = append(rows, versionCheck{Name: item.name, Result: "未找到可用工具", Source: "docker"})
	}
	return rows
}

type dockerToolSpec struct {
	id   string
	name string
}

var dockerToolNames = []dockerToolSpec{
	{"jadx", "jadx"},
	{"apktool", "apktool"},
	{"dexdump", "dexdump"},
	{"strings", "strings"},
	{"frida", "frida"},
	{"sqlmap", "sqlmap"},
	{"nuclei", "nuclei"},
	{"adb", "adb"},
	{"aapt", "aapt"},
	{"aapt2", "aapt2"},
	{"apksigner", "apksigner"},
	{"apkanalyzer", "apkanalyzer"},
	{"r2", "radare2"},
	{"pentest-mcp", "pentest-mcp"},
	{"rust_ASC", "rust_ASC"},
	{"jadx-mcp", "jadx-mcp"},
	{"rea", "rea"},
	{"ctf-mcp", "ctf-mcp"},
	{"java", "java"},
}

func dockerToolDisplayName(id string) string {
	for _, item := range dockerToolNames {
		if item.id == id {
			return item.name
		}
	}
	return id
}
