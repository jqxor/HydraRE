package platform

import (
	"bytes"
	"context"
	"errors"
	"hydrare/internal/host"
	"hydrare/internal/modelapi"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

func stopReason(err error) string {
	var api *modelapi.APIError
	if errors.As(err, &api) {
		switch api.Code {
		case "request_timeout":
			return "模型未在时限内响应，请检查模型连接后恢复。"
		case "transport_reset", "stream_interrupted", "transport_error":
			return "模型连接中断或未建立，请检查网络与模型服务后恢复。"
		}
		return api.Error()
	}
	text := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, syscall.ENOSPC), strings.Contains(text, "no space left on device"), strings.Contains(text, "database or disk is full"), strings.Contains(text, "not enough space on the disk"), strings.Contains(text, "disk quota exceeded"):
		return "存储空间或可用配额不足，请检查报错所在磁盘（工作目录、数据库或设备），释放空间后恢复。"
	case errors.Is(err, context.DeadlineExceeded):
		return "操作超时，未能确认是哪一环节未响应；请查看最近的执行记录。"
	case errors.Is(err, context.Canceled):
		return "执行上下文已取消，请查看停止前的调度和服务记录。"
	case errors.Is(err, os.ErrPermission), strings.Contains(text, "permission denied"):
		return "权限不足，请核对运行账户或设备授权后恢复。"
	case strings.Contains(text, "device offline"):
		return "设备已离线，请重新连接设备并确认授权。"
	default:
		return "运行出错，请查看本轮执行历史中的错误详情。"
	}
}

type versionCheck struct {
	Name   string `json:"name"`
	Result string `json:"result"`
	Source string `json:"source,omitempty"`
}

var versionFlags = map[string]string{"java": "-version", "adb": "version", "jadx": "--version", "apktool": "--version", "apksigner": "version", "aapt": "version", "aapt2": "version", "frida": "--version", "strings": "--version"}
var versionNumber = regexp.MustCompile(`\b[0-9]+(?:\.[0-9]+)+(?:[-+_][0-9]+)?\b`)

type probeOutput struct{ buffer bytes.Buffer }

func (o *probeOutput) Write(p []byte) (int, error) {
	n := len(p)
	if left := 4096 - o.buffer.Len(); left > 0 {
		o.buffer.Write(p[:min(n, left)])
	}
	return n, nil
}

func toolchainVersionKey(tc Toolchain) string {
	var b strings.Builder
	b.WriteString(tc.JavaHome)
	b.WriteByte('\x00')
	b.WriteString(tc.UV)
	for _, tool := range tc.Tools {
		b.WriteByte('\x00')
		b.WriteString(tool.ID)
		b.WriteByte('=')
		b.WriteString(tool.Path)
		if tool.Available {
			b.WriteString(":1")
		} else {
			b.WriteString(":0")
		}
	}
	return b.String()
}

func (rt *RuntimeIntegration) cachedEnvironmentVersions(tc Toolchain) []versionCheck {
	if rt == nil {
		return nil
	}
	key := toolchainVersionKey(tc)
	rt.versionsMu.Lock()
	defer rt.versionsMu.Unlock()
	if len(rt.versions) == 0 || rt.versionsKey != key || time.Since(rt.versionsAt) > 10*time.Minute {
		return nil
	}
	return append([]versionCheck(nil), rt.versions...)
}

// environmentVersions caches version probes for a toolchain snapshot so task
// startup, module handoff, and the auto-loaded 运行环境 skill reuse one probe
// instead of spawning --version commands on every module.
func (rt *RuntimeIntegration) environmentVersions(ctx context.Context, tc Toolchain) []versionCheck {
	key := toolchainVersionKey(tc)
	if rt != nil {
		rt.versionsMu.Lock()
		if len(rt.versions) > 0 && rt.versionsKey == key && time.Since(rt.versionsAt) <= 10*time.Minute {
			rows := append([]versionCheck(nil), rt.versions...)
			rt.versionsMu.Unlock()
			return rows
		}
		rt.versionsMu.Unlock()
	}
	rows := checkVersions(ctx, tc)
	if rt != nil {
		rt.versionsMu.Lock()
		rt.versions, rt.versionsKey, rt.versionsAt = append([]versionCheck(nil), rows...), key, time.Now()
		rt.versionsMu.Unlock()
	}
	return rows
}

func checkVersions(ctx context.Context, tc Toolchain) []versionCheck {
	rows := make([]versionCheck, len(tc.Tools))
	var workers sync.WaitGroup
	for index, tool := range tc.Tools {
		rows[index] = versionCheck{Name: tool.Name, Result: "未找到可用工具", Source: "host"}
		if !tool.Available {
			continue
		}
		flag, ok := versionFlags[tool.ID]
		if !ok {
			rows[index].Result = "已发现，未核验版本"
			continue
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			job, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			cmd := exec.CommandContext(job, tool.Path, flag)
			cmd.Env = withJAVAHome(os.Environ(), tc.JavaHome)
			var output probeOutput
			cmd.Stdout, cmd.Stderr = &output, &output
			rows[index].Result = "版本未核验"
			if err := host.Run(cmd); err != nil {
				if job.Err() == context.DeadlineExceeded {
					rows[index].Result = "检测超时"
				}
				return
			}
			text := output.buffer.String()
			if tool.ID == "adb" {
				for _, line := range strings.Split(text, "\n") {
					if strings.HasPrefix(line, "Version ") {
						text = line
						break
					}
				}
			}
			if version := versionNumber.FindString(text); version != "" {
				rows[index].Result = version
			}
		}()
	}
	workers.Wait()
	return rows
}
