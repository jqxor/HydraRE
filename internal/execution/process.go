package execution

import (
	"context"
	"fmt"
	"hydrare/internal/host"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type bounded struct {
	mu        sync.Mutex
	text      []byte
	file      *os.File
	written   int64
	truncated bool
}

func (b *bounded) Write(v []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.text) < 32<<10 {
		n := min(len(v), (32<<10)-len(b.text))
		b.text = append(b.text, v[:n]...)
	}
	available := max(int64(0), (64<<20)-b.written)
	n := min(len(v), int(available))
	if n > 0 {
		count, err := b.file.Write(v[:n])
		b.written += int64(count)
		if err != nil {
			return count, err
		}
	}
	if n < len(v) {
		b.truncated = true
	}
	return len(v), nil
}
func toolboxCompose(root string) string {
	if value := strings.TrimSpace(os.Getenv("HYDRARE_TOOLBOX_COMPOSE")); value != "" {
		return value
	}
	candidates := []string{
		filepath.Join(root, "docker", "toolbox", "compose.yml"),
		filepath.Join(filepath.Dir(root), "docker", "toolbox", "compose.yml"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func dockerShellCommand(ctx context.Context, root, command string, env []string) (*exec.Cmd, func(), error) {
	compose := toolboxCompose(root)
	if compose == "" {
		return nil, nil, fmt.Errorf("Docker 工具环境未安装：找不到 docker/toolbox/compose.yml")
	}
	composeBin, err := exec.LookPath("docker-compose")
	prefix := []string{}
	if err != nil {
		composeBin, err = exec.LookPath("docker")
		if err != nil {
			return nil, nil, fmt.Errorf("Docker 工具环境不可用：%w", err)
		}
		prefix = []string{"compose"}
	}
	args := append(prefix, "-f", compose, "run", "--rm", "-T", "toolbox", command)
	cmd := exec.CommandContext(ctx, composeBin, args...)
	cmd.Dir = root
	cmd.Env = append(host.SystemEnvironment(env), "HYDRARE_WORKSPACE="+root)
	return cmd, func() {}, nil
}

func envValue(env []string, key string) string {
	for _, item := range env {
		name, value, ok := strings.Cut(item, "=")
		if ok && strings.EqualFold(name, key) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func wslShellCommand(ctx context.Context, command string, env []string) (*exec.Cmd, func(), error) {
	bin, err := exec.LookPath("wsl.exe")
	if err != nil {
		bin, err = exec.LookPath("wsl")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("WSL Linux 环境不可用：%w", err)
	}
	args := []string{}
	if distro := envValue(env, "HYDRARE_WSL_DISTRO"); distro != "" {
		args = append(args, "-d", distro)
	}
	args = append(args, "--", "bash", "-lc", command)
	return exec.CommandContext(ctx, bin, args...), func() {}, nil
}

func Shell(ctx context.Context, root, command string, env []string, id string) (string, int, error) {
	if err := os.MkdirAll(filepath.Join(root, "artifacts", "commands"), 0700); err != nil {
		return "", -1, err
	}
	rel := filepath.Join("artifacts", "commands", id+".log")
	path, err := Path(root, rel)
	if err != nil {
		return "", -1, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", -1, err
	}
	defer f.Close()
	w := &bounded{file: f}
	var cmd *exec.Cmd
	closeShell := func() {}
	switch strings.ToLower(envValue(env, "HYDRARE_SHELL_BACKEND")) {
	case "docker":
		cmd, closeShell, err = dockerShellCommand(ctx, root, command, env)
	case "wsl":
		cmd, closeShell, err = wslShellCommand(ctx, command, env)
	case "host":
		cmd, closeShell, err = shellCommand(ctx, command)
	default:
		if os.Getenv("HYDRARE_DOCKER_TOOLBOX") == "1" {
			cmd, closeShell, err = dockerShellCommand(ctx, root, command, env)
		} else {
			cmd, closeShell, err = shellCommand(ctx, command)
		}
	}
	if err != nil {
		return "", -1, err
	}
	defer closeShell()
	cmd.Dir = root
	cmd.Env = host.SystemEnvironment(env)
	cmd.WaitDelay = time.Second
	cmd.Stdout = w
	cmd.Stderr = w
	err = host.Run(cmd)
	code := -1
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	note := ""
	if w.truncated {
		note = "\n[输出超过64MiB，归档已截断]"
	}
	return string(w.text) + note + fmt.Sprintf("\n[完整输出: %s; exit=%d]", rel, code), code, err
}

var _ io.Writer = (*bounded)(nil)
