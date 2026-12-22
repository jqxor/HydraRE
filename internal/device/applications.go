package device

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"hydrare/internal/host"
)

type Application struct {
	Package string `json:"package"`
	Name    string `json:"name"`
}

// ListApplications keeps package identifiers authoritative. The optional
// companion lookup enriches them with labels without launching any target app.
func (m *Manager) ListApplications(parent context.Context, serial string) ([]Application, string, error) {
	ctx, cancel := m.operationContext(parent, 20*time.Second)
	defer cancel()
	packages, err := m.ListPackages(ctx, serial)
	if err != nil {
		return nil, "", err
	}
	apps := make([]Application, 0, len(packages))
	for _, pkg := range packages {
		apps = append(apps, Application{Package: pkg, Name: pkg})
	}
	if len(apps) == 0 {
		return apps, "", nil
	}
	warning := ""
	labels, err := m.applicationLabels(ctx, serial)
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		labels = m.applicationLabelsFromAPKs(ctx, serial, apps)
		if len(labels) == 0 {
			warning = "应用名称暂不可用，当前显示包名；请等待设备助手准备完成后刷新。"
		} else {
			warning = "部分应用名称来自安装包解析；设备助手就绪后可显示全部本地化名称。"
		}
	}
	for i := range apps {
		if name := strings.TrimSpace(labels[apps[i].Package]); name != "" {
			apps[i].Name = name
		}
	}
	return apps, warning, nil
}

var applicationLabelPattern = regexp.MustCompile(`application-label(?:-[A-Za-z0-9-]+)?:\s*'([^']*)'`)

// applicationLabelsFromAPKs is a best-effort fallback for devices where the
// companion is missing, stale or signed by another build. It pulls only a small
// bounded set of APKs and reads their default label with aapt2; it never
// installs or starts the target app.
func (m *Manager) applicationLabelsFromAPKs(ctx context.Context, serial string, apps []Application) map[string]string {
	aapt2 := m.findBuildTool("aapt2")
	if aapt2 == "" {
		if found, lookErr := host.LookPath("aapt2"); lookErr == nil {
			aapt2 = found
		}
	}
	if aapt2 == "" {
		return nil
	}
	binary, err := m.resolve("adb")
	if err != nil {
		return nil
	}
	fallbackCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	labels := map[string]string{}
	pulled := 0
	for _, app := range apps {
		if pulled >= 8 || fallbackCtx.Err() != nil {
			break
		}
		if app.Name != "" && app.Name != app.Package {
			continue
		}
		raw, err := m.adb(fallbackCtx, binary, serial, "shell", "pm", "path", app.Package)
		if err != nil {
			continue
		}
		remote := ""
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "package:") {
				remote = strings.TrimPrefix(strings.TrimSpace(line), "package:")
				break
			}
		}
		if remote == "" {
			continue
		}
		sizeRaw, sizeErr := m.adb(fallbackCtx, binary, serial, "shell", "stat", "-c", "%s", remote)
		if sizeErr != nil {
			continue
		}
		size, _ := strconv.ParseInt(strings.TrimSpace(string(sizeRaw)), 10, 64)
		if size <= 0 || size > 64<<20 {
			continue
		}
		file, err := os.CreateTemp("", "hydrare-label-*.apk")
		if err != nil {
			continue
		}
		local := file.Name()
		file.Close()
		_ = os.Remove(local)
		_, pullErr := m.options.Runner.Run(fallbackCtx, binary, "-s", serial, "pull", remote, local)
		if pullErr != nil {
			_ = os.Remove(local)
			continue
		}
		pulled++
		out, badgingErr := host.Output(exec.CommandContext(fallbackCtx, aapt2, "dump", "badging", local))
		_ = os.Remove(local)
		if badgingErr != nil {
			continue
		}
		if match := applicationLabelPattern.FindSubmatch(out); len(match) == 2 {
			label := strings.TrimSpace(strings.ReplaceAll(string(match[1]), `\'`, `'`))
			if label != "" && len([]rune(label)) <= 120 && !strings.ContainsAny(label, "\x00\r\n") {
				labels[app.Package] = label
			}
		}
	}
	return labels
}

func (m *Manager) applicationLabels(ctx context.Context, serial string) (map[string]string, error) {
	binary, err := m.resolve("adb")
	if err != nil {
		return nil, err
	}
	lab := &Lab{manager: m, binary: binary, Serial: serial}
	path, err := lab.CompanionPath(ctx)
	if err != nil {
		return nil, err
	}
	args := []string{"-s", serial, "shell", "CLASSPATH=" + path, "app_process", "/system/bin", "--nice-name=hydrare-app-catalog", "com.hydrare.capture.AppCatalog"}
	var out []byte
	if runner, ok := m.options.Runner.(interface {
		RunOutput(context.Context, string, int, ...string) ([]byte, error)
	}); ok {
		out, err = runner.RunOutput(ctx, binary, 4<<20, args...)
	} else {
		out, err = m.options.Runner.Run(ctx, binary, args...)
	}
	if err != nil {
		return nil, err
	}
	var rows []Application
	found := false
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(line, "hydrare_apps=") {
			continue
		}
		if found {
			return nil, fmt.Errorf("重复的应用名称响应")
		}
		found = true
		if err = json.Unmarshal([]byte(strings.TrimPrefix(line, "hydrare_apps=")), &rows); err != nil {
			return nil, err
		}
	}
	if !found {
		return nil, fmt.Errorf("设备助手未返回应用名称")
	}
	labels := map[string]string{}
	for _, app := range rows {
		if !packagePattern.MatchString(app.Package) || len(app.Name) > 4096 || strings.ContainsAny(app.Name, "\x00\r\n") {
			continue
		}
		labels[app.Package] = app.Name
	}
	return labels, nil
}
