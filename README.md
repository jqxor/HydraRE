<p align="center">
  <img src="web/public/brand/hydrare-mark.png" width="88" alt="HydraRe">
</p>

<h1 align="center">HydraRe</h1>

<p align="center">
  面向应用与后端 API 的本地安全审查工作台<br>
  基于 Baiz 工作台二开<br>
  仓库：https://github.com/Seren0721/Biaz.git
</p>

<p align="center">
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-2ea44f"></a>
  <img alt="Go 1.25+" src="https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Node.js 22.13+" src="https://img.shields.io/badge/Node.js-22.13%2B-339933?logo=nodedotjs&logoColor=white">
  <img alt="macOS + Windows" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows-555">
  <a href="https://github.com/jqxor/HydraRE/actions/workflows/local-web.yml"><img alt="CI" src="https://github.com/jqxor/HydraRE/actions/workflows/local-web.yml/badge.svg"></a>
  <a href="https://github.com/jqxor/HydraRE/releases"><img alt="Release" src="https://img.shields.io/github/v/release/jqxor/HydraRE?include_prereleases&sort=semver"></a>
</p>

<p align="center">
  <a href="#快速开始">快速开始</a> ·
  <a href="#它能做什么">功能</a> ·
  <a href="#工作流">工作流</a> ·
  <a href="#架构">架构</a> ·
  <a href="#安全与隐私">安全</a> ·
  <a href="#合规使用">合规</a> ·
  <a href="README.en.md">English</a>
</p>

![HydraRe 工作总览](assets/screenshots/overview.png)

> **数据留在本机。** 工作台、SQLite 和证据都在你的电脑上；只有你主动配置外部模型时，任务上下文才会发送到对应服务地址。

HydraRe 把一次应用安全审查拆成可复核的步骤：选材料、定范围、跑 Agent、留证据、出报告。客户端和服务端可以放在同一个任务里——页面从哪里取数据、服务器实际返回什么、账号和对象是否对得上，都能沿着证据编号查回当时的版本和记录。

它面向多类型应用逆向分析，而不是只服务 Android：当前内置 Android APK 工作流，PE、ELF、Mach-O、压缩包等材料通过统一的材料、证据与报告模型扩展。

## HydraRe 的特点

- **证据先行，而不是一句话结论。** 每个发现都引用证据编号；报告把已确认漏洞、候补漏洞、受阻项和测试缺口分开写。
- **客户端 + 服务端联动。** 同一个任务里可以同时分析应用客户端、Hook、明文流量和后端接口，核对页面显示与响应对象是否一致。
- **多类型应用材料。** 目标不是只做 Android：APK、PE、ELF、Mach-O 和压缩包都进入同一套材料、证据与报告模型；当前先落地 Android APK 工作流，其余格式按路线图接入。
- **设备屏幕墙。** 已登记的真机和模拟器集中展示实时截图，点击卡片打开独立投屏窗口；每个窗口绑定一个设备，互不打断。
- **工具只在容器里。** Agent 执行的 jadx、Frida、nmap、nuclei、YARA 等工具统一跑在 Docker toolbox 中，不写入宿主 PATH。
- **本地优先。** Go 服务、React 工作台和 SQLite 都跑在测试人员自己的电脑上；只有你主动配置外部模型时，任务上下文才会发到对应服务地址。
- **有边界的自动化。** 命令和 HTTP 请求经过护栏策略；破坏性方法默认拦截；每次操作写入审计日志。
- **能交付的报告。** 正式报告固定五章，同时输出 Markdown 和 Word，附证据引用、复现方式和免责声明。

## 它能做什么

| 方向 | 能力 |
| --- | --- |
| **应用客户端** | APK 解析、Manifest / 组件 / 权限、反编译与 Dex 索引、Frida Hook、本地凭证与信任边界分析；PE / ELF / Mach-O 多格式分析在路线图中 |
| **服务端** | 接口测绘、认证 / 对象 / 功能授权、SQL 注入最小证明、RCE 能力点验证、流量重放 |
| **设备** | ADB / 模拟器管理、设备屏幕墙与独立投屏、界面观察与点击、HTTPS CA、VPN 抓包、PCAP 与流量索引 |
| **任务** | 统一执行队列、暂停 / 恢复、多 Agent 分工、上下文预算、模型调用记录 |
| **证据** | 证据编号、流量附件、截图、命令记录、验证收据、五章报告 |
| **沉淀** | 情报库、端点资产、知识库、日志 / 护栏审计、项目导出 |

## 界面

![创建项目](assets/screenshots/new-project.png)

创建项目时填写授权范围；当前 Android 任务还需要选择执行设备，任务、证据和报告都归在同一个项目空间里。

### 设备屏幕墙

左侧导航的「设备屏幕墙」会轮询已登记设备，并以卡片展示当前屏幕。点击任意卡片会按设备分辨率打开独立投屏窗口；窗口标题和串口绑定，不会因为切换其他设备而被覆盖。鼠标和键盘输入只发送到当前投屏窗口。

设备截图只在窗口获得焦点时刷新，窗口失焦后暂停轮询，避免后台持续占用 ADB。

## 快速开始

### 方式一：下载发布包（推荐给普通用户）

到 [Releases](https://github.com/jqxor/HydraRE/releases/latest) 下载对应系统的压缩包，解压到可写目录，双击启动脚本。

| 系统 | 发布包 | 启动方式 |
| --- | --- | --- |
| macOS（Apple Silicon） | `hydrare-darwin-arm64.tar.gz` | 双击 `start-hydrare.command` |
| Windows x64 | `hydrare-windows-amd64.zip` | 双击 `start-hydrare.bat` |

发布包已包含宿主程序和前端资源。使用工作台只需对应架构的系统、可写目录和浏览器。

macOS Intel 机器请从源码构建。若 macOS 提示“无法验证开发者”，右键点击脚本 → **打开**，或在终端执行一次 `xattr -d com.apple.quarantine start-hydrare.command`。

### 方式二：从源码一键启动（推荐给开发者）

源码启动器在 macOS / Linux 上使用 Bash，在 Windows 上使用 Windows PowerShell。首次构建会从 npm 和 Go 模块源下载本机尚未缓存的依赖。

| 依赖 | 版本 | 用途 |
| --- | --- | --- |
| Go | 1.25+ | 后端、Agent 运行时 |
| Node.js 与 npm | Node.js 22.x，至少 22.13 | React 工作台 |
| C 编译器 | macOS 用 Xcode Command Line Tools，Linux 用 GCC 或 Clang，Windows 用 MinGW-w64 GCC | SQLite（CGO） |
| Python（可选） | 推荐 3.13，与 CI 一致 | 手动构建、设备助手校验和发布打包时使用 |
| Android SDK / ADB | 可选 | 设备、模拟器相关任务 |
| Docker Desktop | 运行 Agent 工具命令时必需 | 安全工具容器（jadx、Frida、nmap、YARA 等） |
| Frida | 可选 | 设备侧动态 Hook；不建议装到宿主机 |

**macOS / Linux**

```sh
git clone https://github.com/jqxor/HydraRE.git
cd HydraRE
./start.command
```

也可以在 Finder 里双击 `start.command`。首次运行会安装前端依赖并编译，之后只在源码变化时重建。如果提示没有执行权限，先运行 `chmod +x start.command`。

**Windows**

```bat
git clone https://github.com/jqxor/HydraRE.git
cd HydraRE
start.bat
```

也可以双击 `start.bat`，或在 PowerShell 中运行：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\start.ps1
```

脚本会检查 Go / Node.js / C 编译器，按需执行 `npm ci`、`npm run build` 和 `go build`，然后在 `http://127.0.0.1:39190` 启动后端。桌面界面请运行 `HydraRe.exe`（Electron）；关闭终端窗口即停止服务。

常用参数：

| 用途 | macOS / Linux | Windows |
| --- | --- | --- |
| 强制重新构建 | `--rebuild` | `-Rebuild` |
| 不额外打开浏览器（兼容参数） | `--no-open` | `-NoOpen` |
| 换监听地址 | `--addr 127.0.0.1:39195` | `-Addr 127.0.0.1:39195` |
| 换数据目录 | `--data-dir ./work2` | `-DataDir .\work2` |

### 方式三：手动构建

macOS / Linux：

```sh
npm --prefix web ci
python3 scripts/build.py
./bin/hydrare
# 另一个终端：安装版 HydraRe.exe，或 desktop 目录 npm start
```

Windows PowerShell（先准备好 MinGW-w64 GCC）：

```powershell
npm --prefix web ci
python scripts/build.py
.\bin\hydrare.exe
# 另一个终端：.\desktop\dist\win-unpacked\HydraRe.exe
```

`scripts/build.py` 会额外校验仓库自带的 Android 设备助手，需要 Python 3。只跑宿主时，一键脚本已经足够。

### 工具容器

所有 Agent 工具命令在 `hydrare-toolbox` 中执行。首次使用先构建镜像：

```powershell
docker compose -f docker/toolbox/compose.yml build
docker compose -f docker/toolbox/compose.yml run --rm toolbox "jadx --version"
```

桌面版会自动设置 `HYDRARE_DOCKER_TOOLBOX=1`，并把工作区挂载为 `/work`。设置页的 Docker 工具环境按钮首次点击会自动构建镜像；构建完成后按钮变为「一键启动 + 环境检测」，启动 toolbox 并刷新容器内的工具版本。当前镜像包含：

- `jadx`、`apktool`、`binwalk`
- `radare2` 6.2.6（`r2`，反编译与函数分析）
- 内置 MCP：`pentest-mcp`、`rust_ASC`、`jadx-mcp`、`rea mcp`
- `rea` / `rea-agents` 7.2.0（https://github.com/morluto/rea ），对应逆向 skill `reverse-engineer-anything`（含 `references/`）同步在默认技能库与镜像 `/opt/hydrare-skills/`
- `frida` / `frida-tools`、`adb`、`tcpdump`
- `nmap`、`nuclei`、`ffuf`、`interactsh-client`
- `sqlmap`、Android platform-tools 与 build-tools（`aapt`、`aapt2`、`apksigner`、`dexdump`、`apkanalyzer`）
- `file`、`readelf`、`objdump`、YARA、LIEF、pefile、capstone
- `python`、`node` 24、`default-jdk-headless`（完整 JDK，供 REA Android 静态分析）、`gcc`、`clang`、`gdb`、`qemu`

容器限制：

```text
read_only root
cap_drop ALL
no-new-privileges
network 默认 bridge
工作区只挂载 /work
工具缓存写入 hydrare-tool-cache volume
```

容器默认不挂载 Docker socket。设备 USB 不会自动暴露给容器；设备管理、ADB 授权和投屏仍在宿主完成。需要容器访问 ADB 时，按 `docker/toolbox/README.md` 显式配置 `ADB_SERVER_SOCKET`。

### 第一次打开

1. **先注册设备。** 在「设备与模拟器」注册 ADB 真机或模拟器。当前 Android 任务仍需要绑定执行设备。
2. **创建项目。** 在「项目空间」或总览页点击「创建项目」，填写项目名称、授权范围和执行设备。授权范围可以留空，但留空只表示不额外过滤 HTTP(S) 地址。
3. **配置模型。** 在「设置 → 快速接入模板」填写模型服务，支持 OpenAI Responses、Chat Completions 和 Anthropic Messages 三种格式。任务执行需要模型；样本库、设备管理和流量采集可以先独立使用。如果本机已登录 Open Design，可直接点击「导入 OpenDesign」：它读取本机 AMR 运行时凭证并加密保存，默认使用 `deepseek-v4.1-flash`，不会把密钥回传给界面。
4. **确认 Docker。** 如果任务要调用 jadx、nmap、YARA 等工具，先在「设置」确认 Docker 工具环境可用。Docker 未启动时，Agent 的命令会失败，不会回退到宿主工具。
5. **数据目录。** 桌面版默认是 `%APPDATA%\HydraRe\data`，源码启动默认是仓库下的 `work/`。可以备份、迁移，或用 `--data-dir` / `HYDRARE_DESKTOP_DATA_DIR` 指向其他位置。

## 工作流

1. **建项目，写授权范围。** 授权范围可以是 URL、域名或 IP；留空不会额外过滤 HTTP(S) 地址，但采集到第三方地址不代表已授权测试。
2. **选材料，定方向。** 选择应用材料、执行设备和测试方向（服务端 / 客户端 / 两端）。当前 Android 工作流选择 APK；PE、ELF、Mach-O 等静态材料不绑定设备的入口在路线图中。不知道 API 时，可以只选服务端、留空入口，先做被动采集。
3. **启动任务。** 任务进入统一队列；Agent 按节点执行，必要时派发子 Agent。任务可以暂停、恢复或取消，已有材料保留。
4. **核对证据。** 在「证据」页看原始记录，在「发现」页看验证状态、严重度和证据引用。模型漏填的证据编号，宿主会尝试从同一任务中唯一关联的记录补回。
5. **生成报告。** 正式报告固定五章：App 信息、已打通漏洞、漏洞详情、候补漏洞、免责声明。Markdown 和 Word 同时写入任务目录的 `result/`。

### 不知道服务端 API 时

只勾选「服务端」，选择已登记的设备和 APK，留空服务端入口。保存任务后点击「开始采集」，在设备上操作需要观察的页面，然后点击「结束采集」。此模式不进入主动测试队列。

候选列表只展示实际观察到的地址：HTTP 明文可见方法和路径，不保存查询串或报文；TLS 密文只显示目的地址。没有流量或未操作到某个页面，不代表应用没有相关接口。可选的「AI 入口归类」会在手动结束时把候选来源地址（不含路径）发送给指定模型，让它建议优先核对哪一个；默认只在本地采集。标记业务入口不会修改项目授权范围，也不会启动测试。

## 架构

```text
┌──────────────────────────────────────────────┐
│  React 工作台（web/）                         │
│  总览 · 任务 · 队列 · 流量 · 资产 · 报告       │
└──────────────────────┬───────────────────────┘
                       │ HTTP 127.0.0.1
┌──────────────────────▼───────────────────────┐
│  Go 宿主（internal/platform）                 │
│  任务 / 证据 / 队列 / 护栏 / 审计 / 报告       │
└───────┬──────────────────────────┬───────────┘
        │                          │
┌───────▼──────────────┐  ┌────────▼──────────┐
│ Agent 运行时          │  │ 设备与流量         │
│ 会话 · 工具 · 子 Agent│  │ ADB · VPN · Frida  │
│ 上下文预算 · 模型协议  │  │ HTTPS CA · PCAP    │
└──────────────────────┘  └───────────────────┘
```

| 源码入口 | 职责 |
| --- | --- |
| `cmd/hydrare/` | 单二进制入口；`report`、`import-legacy`、`mcp-intel`、`mcp-exec` 子命令 |
| `internal/agent/` | Go 实现的 Agent 运行时：会话、turn 状态机、上下文预算、工具调度、子 Agent |
| `internal/platform/` | 项目、任务、证据、队列、护栏、设备、流量、情报、报告生成 |
| `internal/modelapi/` | Responses / Chat Completions / Anthropic Messages 协议适配 |
| `internal/guard/` | 命令与 HTTP 护栏，策略快照带 SHA-256 摘要 |
| `internal/traffic/` | 本地 MITM 代理：HTTP/1.1 明文、TLS、WebSocket 握手记录 |
| `internal/device/` | ADB、模拟器、VPN 抓包、Frida、界面自动化 |
| `internal/reportdoc/` | Word（docx）报告排版 |
| `docker/toolbox/` | 安全工具容器：jadx、r2、Frida、nmap、YARA、LIEF、ADB、tcpdump |
| `android-capture/` | Android 设备助手（Java，AGPL-3.0） |
| `web/src/` | React + TypeScript 工作台 |

## 安全与隐私

- **只监听本机。** 服务绑定 `127.0.0.1` / `::1`，校验 `Host`、`Origin` 和 `Sec-Fetch-Site`；内部接口另需运行会话的 Bearer token。
- **凭证加密。** 保存的模型密钥、账号和 Token 用 AES-GCM 加密，密钥在工作区的 `secret.key`。**备份 `work/` 时请一起备份 `secret.key`；丢失后无法解密历史凭证。**
- **工具隔离。** 安全工具运行在只读根文件系统、`cap_drop ALL`、`no-new-privileges` 的容器中；默认不挂载 Docker socket。
- **操作审计。** 每次 API 操作、护栏判定和模型调用都有记录，可按项目、任务和时间导出。
- **默认不外发。** 项目不含遥测或统计上报。只有你配置的外部模型、下载源、应用商店和目标站点会产生网络请求；使用外部模型时，任务上下文会发送到所配置的服务地址。
- **数据保留。** 任务结束、失败或取消后，平台不会自动删除任务目录中的材料。`work/` 可能包含 Cookie、Token、账号和业务数据，请限制访问并自行制定保留周期。

### 设备与抓包的边界

- HTTPS 解密依赖测试 App 的证书信任和协议支持。当前解密通道使用 HTTP/1.1；WebSocket 升级后只记录握手。
- 设备 VPN 可能阻断 IPv6 和非 DNS UDP。报告会分别统计已解密交换、升级握手和采集器记录的阻断事件。
- Frida 需要本机客户端与设备 Server 版本一致；版本相同不代表协议连接已经就绪。
- 运行设置中的 Docker 工具环境只检查容器和镜像状态，不在宿主机安装工具。任务准备时会在时间线记录工具版本；需要 Frida 的设备任务另行核对设备侧 Server，版本不一致时不启动该 Server。
- “高危 0 项”和“还有观察待核实”可以同时成立。看不到明文时，应结合采集状态解读结果。

## 路线图：多文件分析

当前主流程仍以 Android APK + 设备为主。通用文件分析处于设计阶段，尚未进入生产任务：

- 支持 PE、ELF、Mach-O、APK/AAB、ZIP/固件等文件类型
- 上传后按魔数和结构自动分类，不再强制绑定 Android 设备
- 静态分析不要求设备；只有动态执行才要求模拟器或真机
- 同一个材料包内保留 APK → `.so`、压缩包 → 子文件、导入表 → 依赖等关系
- 分析器继续在 Docker toolbox 中运行

设计文档：[design/multi-file-analysis.md](design/multi-file-analysis.md)。在数据模型和任务类型落地前，创建任务仍需选择设备并选择 Android APK。

## 报告如何处理不确定性

HydraRe 从本机记录生成内审摘要：按严重度列出已确认发现，并单列待确认、受阻和未满足的验收项。即使任务还没完成，也可以先打开报告页查看已有结果。模型收尾时漏填的证据编号，宿主会尝试从同一任务中唯一关联的现有记录补回并写明来源；关联存在歧义时，摘要保留观察和缺口。

## 数据放在哪里

### 默认目录布局

桌面安装版的数据根目录：

```text
C:\Users\<用户名>\AppData\Roaming\HydraRe\data
```

项目 / 任务与全局样本的默认位置：

```text
<数据根目录>\workspaces\<项目ID>\<任务ID>\
<数据根目录>\samples\<样本ID>.blob
```

源码启动时，数据根目录默认是仓库下的 `work/`，布局相同：

```text
work\workspaces\<项目ID>\<任务ID>\
work\samples\<样本ID>.blob
```

其他同级目录：

```text
<数据根目录>\resources\                 资源采集
<数据根目录>\appstore-downloads\        应用商店下载
<数据根目录>\hydrare.sqlite             主数据库
<数据根目录>\agent.sqlite               Agent 数据库
<数据根目录>\secret.key                 凭证加密密钥
```

### 可选路径

| 路径 | 默认值 | 修改方式 | 生效范围 |
| --- | --- | --- | --- |
| 整个数据根目录 | 桌面版 `%APPDATA%\HydraRe\data`；源码版 `work/` | 桌面版设置 `HYDRARE_DESKTOP_DATA_DIR`；源码版 `-data-dir` 或 `start.command --data-dir` | 新启动的实例 |
| 工作目录 | 数据根目录 | 「设置 → 工作空间设置 → 工作目录」 | 新建项目和之后入库的全局样本 |
| 项目 / 任务 | `<工作目录>\workspaces\<项目ID>\<任务ID>` | 随工作目录变化；已有项目保留原路径 | 新建项目 |
| 全局样本 | `<工作目录>\samples` | 随工作目录变化；已有样本保留原路径 | 之后上传的样本 |

当前数据库目录是：

```text
C:\Users\<用户名>\AppData\Roaming\HydraRe\data
```

主数据库为 `hydrare.sqlite`，Agent 数据库为 `agent.sqlite`。桌面版启动 sidecar 时使用同一个 `data` 目录；源码版对应 `work/`。

`工作目录` 可以指向任意本机可写目录。修改前请结束执行、排队、下载和采集操作；HydraRe 不会自动搬移已有项目或样本，旧目录需要自行保留或迁移。

当前版本没有为「项目 / 任务」和「全局样本」分别提供独立路径输入框；它们跟随工作目录。若需要把两者拆到不同磁盘，需要在数据模型中增加两个独立根路径，而不是只改输入框。

- SQLite 保存任务状态和证据索引；任务目录保存样本、截图、报文、报告和 `closure.json`。
- 日志审计可按项目、任务、时间导出 JSONL；流量审计可导出流量索引或设备 IP 包（PCAP，每包最多 4096 字节）。
- 已结束任务的验证区可下载 `closure.json`；新结束的任务也会在 `artifacts/closure.json` 保存快照。
- 上述文件可能含敏感信息，请限制访问。

## 合规使用

HydraRe 适用于自有系统的内部安全审查、受明确授权的委托测试和使用合成数据的教学演示。在中国大陆开展真实测试时，建议按以下原则处理授权、证据和漏洞信息。以下内容不构成法律意见。

- **测试授权。** 在委托书或项目工单中列明 App 包名、API 域名、测试账号、允许的操作和测试时段。App 调用第三方支付或登录服务时，对第三方接口开展主动测试前应另行核实授权。法律禁止非法侵入他人网络、干扰网络正常功能和窃取网络数据。[《网络安全法》第二十九条](https://www.cac.gov.cn/2025-12/29/c_1768735112911946.htm) · [《刑法》第二百八十五、二百八十六条](https://www.samr.gov.cn/zw/zfxxgk/fdzdgknr/bgt/art/2025/art_890f1333b6284c3cbb225c3cd2647c4b.html)
- **证据留存。** 优先使用测试账号和合成订单；截图、报文或日志涉及可识别个人时，应明确处理目的和合法依据，只收集审查所需字段，并限制查阅和导出权限。[《数据安全法》第二十七、三十二条](https://sxca.miit.gov.cn/zwgk/zcwj/flfg/art/2021/art_2a2b4638efae428ebf67ac4e0fdda8a6.html) · [《个人信息保护法》第六、十三、十九、五十一条](https://hbca.miit.gov.cn/xxgk/zcwj/flfg/art/2022/art_bdbf836daf6049788148d12f343c4a77.html)
- **外部模型。** 发送含个人信息的任务上下文前，核对接收方、处理地点和必要字段；委托处理时应约定目的、期限、方式和保护措施。向境外提供个人信息时，还须履行适用的出境义务。[《个人信息保护法》第二十一条、第三章](https://hbca.miit.gov.cn/xxgk/zcwj/flfg/art/2022/art_bdbf836daf6049788148d12f343c4a77.html)
- **漏洞通报与披露。** 发现网络产品漏洞后，优先通过产品提供者的安全联系渠道提交影响版本、证据和修复建议。公开发布应遵守法定时序和内容限制，并同步提供修补或防范措施。[《网络产品安全漏洞管理规定》第九条](https://www.cac.gov.cn/2021-07/13/c_1627761607640342.htm)

**作者免责声明。** 使用者应在测试前取得相应授权，并对测试范围、数据处理及报告披露负责。对于仅因使用者未经授权测试、超出授权范围操作或擅自披露审查材料而造成的损失，项目作者在法律允许的范围内不承担赔偿责任。本声明不免除作者依法应当承担的责任。[《中华人民共和国民法典》第五百零六条](https://www.court.gov.cn/zixun/xiangqing/233181.html)

## 常见问题

**Windows 提示 `gcc: executable file not found in %PATH%`**
安装 MSYS2 后执行 `pacman -S --needed base-devel mingw-w64-x86_64-gcc`，把 `C:\msys64\mingw64\bin` 加入 PATH，然后重新运行 `start.bat`。脚本也会自动查找这个目录。

**macOS 提示无法打开 `start.command`**
右键 → 打开，或在终端执行 `xattr -d com.apple.quarantine start.command`。也可以直接运行 `./scripts/start.sh`。

**端口 39190 被占用**
源码启动时换一个地址：`./start.command --addr 127.0.0.1:39195`；Windows 用 `start.bat -Addr 127.0.0.1:39195`。桌面版会自动选择空闲端口，不需要手动改端口。桌面界面只通过 Electron 的 `HydraRe.exe` 打开；外部浏览器启动模式已移除。

**Docker 工具环境不可用**
先确认 Docker Desktop 已启动，然后执行 `docker compose -f docker/toolbox/compose.yml build`。桌面版会在 `docker/toolbox/compose.yml` 存在时启用容器执行；如果文件缺失或 Docker 未运行，Agent 的 shell 命令会直接失败，不会回退到宿主机工具。

**投屏窗口点开后没有画面**
设备必须处于在线且已授权状态。先在「设备与模拟器」确认 `adb devices` 能看到设备，再回到「设备屏幕墙」点击卡片。投屏窗口按设备分辨率打开；窗口失焦时截图会暂停刷新。

**`npm ci` 失败**
先确认 Node.js 版本 ≥ 22.13，再删除 `web/node_modules` 重试。网络受限时可以先配置 npm 镜像。

**页面能打开但没有流量**
先看任务时间线和采集状态。HTTPS 需要任务 CA 被测试 App 信任；证书固定、非 HTTP/1.1 协议或 VPN 阻断都可能让明文不可见。看不到明文时，报告会保留对应的诊断记录，而不是把密文当作明文证据。

**报告为空或只有部分章节**
报告需要任务材料；未完成的任务也可以查看已有结果，但“候补漏洞”和“测试缺口”会明确标出。正式报告在任务目录的 `result/`。

**如何清空测试数据**
在项目空间删除项目，或在任务工作台删除任务；对应任务目录会随删除流程清理。想完全隔离，用 `--data-dir ./work-demo` 启动新的数据目录。不要直接删除 `work/secret.key`，否则已保存凭证无法解密。

**升级后数据还在吗**
在。源码版数据默认在 `work/`，桌面版在 `%APPDATA%\HydraRe\data`；升级二进制或重新构建不会删除它。升级前建议备份数据目录和 `secret.key`。

## 开发

```sh
make dev        # 启动 Go 服务（前端另开 make web）
make web        # Vite 开发服务器
make test       # Go 全量测试 + 前端测试 + 构建
make test-go    # go test -race ./...
make test-web   # npm --prefix web test && npm --prefix web run build
make build      # 校验设备助手、构建前端、编译 bin/hydrare
make package    # 生成当前系统的发布包
```

当前测试规模：约 796 个 Go 测试函数、361 个前端用例。CI 在 macOS 和 Windows 上运行 `go test -race`、前端测试和构建；Windows 还包含设备、流量和生命周期回归。

## 贡献

欢迎 Issue 和 PR。提交前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)，并确保：

- `gofmt` / `go vet ./...` / `go test -race ./...` 通过；
- `npm --prefix web test` 和 `npm --prefix web run build` 通过；
- 不提交 `work/`、真实客户数据、密钥或未脱敏的报文；
- 在 PR 描述中说明用户可见的变化和验证方式。

安全问题请不要开公开 Issue，按 [SECURITY.md](SECURITY.md) 私密报告。

## 许可证

本项目以 **GNU Affero General Public License v3.0（AGPL-3.0-only）** 发布，见 [LICENSE](LICENSE)。

HydraRe 是基于 [Baiz](https://github.com/Seren0721/Biaz)（Copyright (C) 2026 Baiz contributors）修改的衍生版本；原项目的版权与许可证声明按 AGPL-3.0 保留，详见 [NOTICE](NOTICE)。

`android-capture/` 是 Android 设备助手，派生自 [HTTP Toolkit for Android](https://github.com/httptoolkit/httptoolkit-android)，同样以 AGPL-3.0 发布；其来源、修改和第三方声明见 [android-capture/THIRD_PARTY.md](android-capture/THIRD_PARTY.md) 与 [android-capture/LICENSE](android-capture/LICENSE)。内置 APK（`internal/companion/hydrare-device.apk`）由该目录构建。

界面字体 IBM Plex Sans / IBM Plex Mono 使用 SIL Open Font License 1.1，许可文件在 `web/public/fonts/`。其余依赖的许可证随各自模块保留。完整说明见 [NOTICE](NOTICE)。

---

HydraRe 用于**授权范围内**的安全审查。请先取得授权，再开始测试。
