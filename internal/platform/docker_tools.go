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
	compose := dockerToolboxCompose(root)
	if compose == "" {
		return nil, fmt.Errorf("Docker 工具环境未安装：找不到 docker/toolbox/compose.yml")
	}
	bin, err := exec.LookPath("docker-compose")
	prefix := []string{}
	if err != nil {
		bin, err = exec.LookPath("docker")
		if err != nil {
			return nil, fmt.Errorf("Docker 工具环境不可用：%w", err)
		}
		prefix = []string{"compose"}
	}
	args := append(prefix, "-f", compose, "run", "--rm", "-T", "toolbox", script)
	job, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(job, bin, args...)
	cmd.Dir = root
	cmd.Env = append(host.SystemEnvironment(nil), "HYDRARE_WORKSPACE="+root)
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

// dockerToolVersions runs one bounded container command and reports the same
// tool set as the legacy host probe. No host PATH lookup is involved.
func dockerToolVersions(ctx context.Context, root string) []versionCheck {
	script := `for tool in jadx apktool dexdump strings frida sqlmap nuclei adb aapt aapt2 apksigner apkanalyzer java; do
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
