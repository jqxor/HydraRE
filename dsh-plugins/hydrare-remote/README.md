# HydraRe Remote（DSH 远程端插件）

支持两种连接方式：**直连**（USB `adb forward` / 可信局域网）和 **relay**（公网 WSS，出站连接，端到端加密）。

把手机上的 DSH 变成一个受令牌保护的设备执行节点：PC 侧 HydraRe 可以通过本机 ADB 转发或局域网调用它，执行 `shell`、`adb`、UI 操作和环境扫描。插件不依赖 HydraRe 仓库运行，也不需要云端账号；默认只监听 `127.0.0.1`。

## 为什么是它

- **不引入新的端口暴露面**：默认绑定 `127.0.0.1:17890`，PC 通过 `adb forward tcp:17890 tcp:17890` 访问；跨网段时再显式改 `host` 或用后续的 HydraRe relay。
- **令牌是唯一边界**：首次启动生成 32 字节令牌，写入 `~/.dsh/hydrare-remote.json`（0600），不打印到日志。
- **默认拒绝危险 ADB 动作**：`adb root/remount/reboot/recovery/sideload` 直接返回 403。
- **输出有界**：请求体 1 MiB、输出 1 MiB、超时 1–300 秒。
- **可审计**：`~/.dsh/hydrare-remote-audit.log` 只记录方法、请求 ID、耗时、成功/失败，不记录令牌和完整命令。

## 安装（手机 DSH / Termux）

把本目录复制到手机，例如 `/data/data/com.termux/files/home/dsh-plugins/hydrare-remote`，然后把它加入 DSH profile 的依赖：

```sh
# 以 Termux 为例；DSH_HOME 按你的安装调整
export DSH_HOME="$HOME/.dsh"
mkdir -p "$DSH_HOME/profiles/desktop"
npm install --prefix "$DSH_HOME/profiles/desktop" "$HOME/dsh-plugins/hydrare-remote"
```

重启 DSH（或让 profile 重新加载）。`package.json` 里的 `dsh.bundle.patch` 会插入 `hydrare-remote` 行；如果 profile 使用显式 composition，把 `cordis.patch.yml` 里的 insert 行合入即可。

首次启动会生成：

```
~/.dsh/hydrare-remote.json
{
  "token": "…64 位十六进制…",
  "host": "127.0.0.1",
  "port": 17890
}
```

读取令牌（只在本机读，不要把令牌贴到聊天/截图里）：

```sh
cat ~/.dsh/hydrare-remote.json
```

## PC 侧连接

USB / 模拟器：

```sh
adb forward tcp:17890 tcp:17890
```

局域网（显式风险）：

```sh
# 插件配置改为 host: 0.0.0.0 后重启 DSH；仅限可信私网
adb shell ip route   # 找手机局域网地址
curl http://<phone-ip>:17890/health
```

> 公网场景不要直接暴露这个端口。等 HydraRe relay 落地后，由 relay 的出站连接 + Noise 端到端加密承载同一套 RPC。

## 调用示例

```sh
TOKEN='…'
curl -s http://127.0.0.1:17890/rpc \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"env","params":{}}'
```

仓库自带一个小客户端：

```sh
node dsh-plugins/hydrare-remote/client.mjs http://127.0.0.1:17890 env
node dsh-plugins/hydrare-remote/client.mjs http://127.0.0.1:17890 device.adb '{"args":["shell","pm","list","packages"]}'
node dsh-plugins/hydrare-remote/client.mjs http://127.0.0.1:17890 shell.exec '{"command":"id -u","timeout_ms":10000}'
```

## RPC 方法

| 方法 | 参数 | 返回 |
|---|---|---|
| `node.info` | `{}` | 版本、平台、shell/adb 路径、能力 |
| `env` | `{}` | 机型、厂商、SDK、ABI、UID、助手路径 |
| `shell.exec` | `{command, cwd?, timeout_ms?}` | `stdout/stderr/exit_code/timed_out` |
| `device.adb` | `{args: string[], timeout_ms?}` | ADB 输出与退出码；危险动词 403 |
| `device.ui.dump` | `{}` | `uiautomator dump` + XML 文本 |
| `device.ui.tap` | `{x, y}` | 点击结果 |
| `device.ui.swipe` | `{x1,y1,x2,y2,duration_ms?}` | 滑动结果 |
| `device.ui.text` | `{text}` | 输入结果 |
| `device.logcat` | `{lines?}` | logcat 尾部 |
| `agent.prompt` | `{prompt, timeout_ms?}` | 调用手机端配置的 Agent 命令；未配置返回 501 |
| `device.environment.scan` | `{}` | 触发一次本机 `getprop` 扫描（插件侧，不涉及 HydraRe 的 CA/VPN 准备） |

所有方法都要求 `Authorization: Bearer <token>`，`/health` 除外。

### 手机端 Agent

配置 `agentCommand` 后，`agent.prompt` 会执行该命令，并通过环境变量传入：

- `HYDRARE_AGENT_PROMPT`：任务提示
- `HYDRARE_AGENT_TIMEOUT_MS`：超时毫秒

示例：`agentCommand: 'dsh exec --prompt "$HYDRARE_AGENT_PROMPT"'`。命令由手机端负责，插件只做转发和有界执行。

## P2P（WebRTC）

手机插件提供 `p2p.offer` 信令方法。PC 侧 `hydrare-remote-tools` 建立 WebRTC DataChannel 后，内容使用 X25519 + HKDF + AES-256-GCM 二次加密；relay 只负责交换 SDP，不接触数据通道内容。

- `p2pKey` 可选；默认用 `secret` 或 `token`
- `stun` 可配置，默认 `stun:stun.l.google.com:19302`；设 `false` 只用 host candidate
- 打洞失败由 PC 侧自动回退到 relay/直连

## 测试

```sh
cd dsh-plugins/hydrare-remote
npm test
```

测试覆盖：健康检查、未授权拒绝、`node.info`、危险 ADB 拒绝、环境扫描；不依赖真实手机。

## Relay 模式（公网）

relay 只做配对和转发，不解析内容；手机和 PC 用同一个 32 字节 secret 做 AES-256-GCM，relay 只看到 token 哈希。

PC 上启动 relay：

```sh
go run ./cmd/hydrare-relay -addr :8787 -cert relay.crt -key relay.key
```

生成一组配对参数：

```sh
go run ./cmd/hydrare-remote -pair -relay https://relay.example.com
```

输出里的 `device` / `secret` 填进手机插件配置（`secret` 只放手机和 PC，不放 relay）：

```yaml
- insert:
    - id: hydrare-remote
      name: 'dsh-hydrare-remote'
      config:
        host: 127.0.0.1
        port: 17890
        relay: wss://relay.example.com
        device: dev-...
        secret: 64位十六进制
```

PC 调用：

```sh
go run ./cmd/hydrare-remote \
  -relay https://relay.example.com \
  -device dev-... -secret 64位十六进制 \
  -method env
```

- relay 可以放在 Nginx/Caddy 后面只暴露 `443`，Go 进程监听明文 HTTP；
- 也可以给 `hydrare-relay` 直接传 `-cert/-key`；
- 当前 token 哈希是 relay 的路由凭证，**secret 才是内容密钥**；生产环境请用 WSS、限制 relay 访问日志、按任务轮换 secret。

## 与 HydraRe 的衔接

- HydraRe 的 `device_environment_scan` 工具用于任务内刷新**宿主侧**设备环境（CA、Root、Frida 资源、伴侣 APK 登记），和本插件的 `device.environment.scan` 是两层：
  - 插件层只读设备事实；
  - HydraRe 宿主层负责 CA/VPN/助手/调试资源。
- 当前插件是“直连版”：USB 转发或可信局域网。跨 NAT 的公网远程由后续 HydraRe relay 接管，协议保持 JSON-RPC 不变。
