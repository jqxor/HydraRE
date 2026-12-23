# HydraRe Remote Tools（PC 侧 DSH 插件）

把手机上的 `hydrare-remote` 插件暴露成 PC 侧 DSH 工具：状态、远程 ADB、手机 shell、UI 操作，以及可选的手机端 Agent。

## 连接方式

### 直连 / USB

手机上 `hydrare-remote` 默认监听 `127.0.0.1:17890`。PC 建立 ADB 转发：

```sh
adb forward tcp:17890 tcp:17890
```

PC 插件配置：

```yaml
- insert:
    - id: hydrare-remote-tools
      name: dsh-hydrare-remote-tools
      config:
        baseUrl: http://127.0.0.1:17890
        token: 手机 ~/.dsh/hydrare-remote.json 里的 token
```

### Relay / 公网

手机和 PC 使用同一个 `device` / `secret`，token 由 secret 派生：

```yaml
- insert:
    - id: hydrare-remote-tools
      name: dsh-hydrare-remote-tools
      config:
        relay: wss://relay.example.com
        device: dev-...
        secret: 64位十六进制
```

PC 不需要 `adb forward`，也不需要知道手机地址。

## P2P（WebRTC）

默认优先尝试 P2P。信令仍走当前直连/relay，但音视频/数据主体通过 WebRTC DataChannel 直连：

```text
PC ── 信令（token/relay）── 手机
PC ── DTLS + AES-GCM ───── 手机
```

- WebRTC 自带 DTLS，应用层再加 X25519 + HKDF + AES-256-GCM
- 握手用 token/secret 做 HMAC，防止信令被篡改后中间人
- 每个方向独立密钥、严格递增序号，拒绝重放/乱序
- 默认 STUN：`stun:stun.l.google.com:19302`；可用 `stun` 配置替换
- NAT 打洞失败时自动回退到 relay/直连 RPC
- `hydrare_phone_p2p` 可显式建立/检查 P2P

配置：

```yaml
config:
  p2p: true
  stun: stun:stun.l.google.com:19302
  # 可选；默认用 token/secret 作为 PSK
  p2pKey: 64位十六进制
```

如果不想让应用层 P2P 先尝试：

```yaml
config:
  p2p: false
```

## 本机 ADB / Frida

PC 侧还提供两个直接在本机执行、不依赖手机插件的工具，用于验证 USB 设备和 Frida：

| 工具 | 作用 |
|---|---|
| `hydrare_local_adb` | 在本机执行 ADB（例如 `devices`、`shell getprop`），危险动词拒绝 |
| `hydrare_local_frida_ps` | 列出 USB 设备的 Frida 进程；优先 `frida-ps`，回退 `python -m frida_tools.ps` |

配置可指定路径：

```yaml
config:
  adbPath: adb
  fridaCommand: frida-ps
```

## 工具

| 工具 | 作用 |
|---|---|
| `hydrare_local_adb` | 本机 ADB 读取 USB/TCP 设备 |
| `hydrare_local_frida_ps` | 本机 Frida 进程列表 |
| `hydrare_phone_p2p` | 建立 WebRTC P2P 加密通道 |
| `hydrare_phone_status` | 手机 DSH 插件版本、机型、SDK、ABI、shell/adb 路径 |
| `hydrare_phone_adb` | 在手机侧执行 `adb` 参数，例如 `["shell","pm","list","packages"]` |
| `hydrare_phone_shell` | 在手机 shell 中执行命令 |
| `hydrare_phone_ui` | UI dump / tap / swipe / text |
| `hydrare_phone_agent` | 把 prompt 转发给手机侧 Agent |

## 手机端 Agent

手机插件支持 `agentCommand`：

```yaml
config:
  agentCommand: 'dsh exec --prompt "$HYDRARE_AGENT_PROMPT"'
```

`hydrare_phone_agent` 会设置：

- `HYDRARE_AGENT_PROMPT`：任务提示
- `HYDRARE_AGENT_TIMEOUT_MS`：超时毫秒

命令由手机端配置决定；没有配置时该工具返回 501，其他远程 ADB/UI 工具不受影响。

## 安全

- 直连 token 是唯一认证边界；不要公开手机端口。
- relay 只看到 token 哈希，内容用 AES-256-GCM；secret 只保存在手机和 PC。
- `hydrare_phone_adb` 仍在手机插件侧拒绝 `root/remount/reboot/recovery/sideload`。
- 所有输出有界，超时 1–300 秒。

## 安装

在 PC 的 DSH **Plugins → Add plugin** 选择本目录，或在 profile 中把本包加入依赖。安装后需要重启/重载 profile 让工具注册生效。

## 测试

```sh
cd dsh-plugins/hydrare-remote-tools
npm test
```
