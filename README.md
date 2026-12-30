<p align="center">
  <img src="web/public/brand/hydrare-mark.png" width="88" alt="HydraRe">
</p>

<h1 align="center">HydraRe</h1>

<p align="center">
  本地多平台安全审查与 CTF 解题工作台<br>
  Android · Windows · Linux · CTF · Electron 桌面端
</p>


<p align="center">
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-2ea44f"></a>
  <img alt="Go 1.25+" src="https://img.shields.io/badge/Go-1.25%2B-00ADD8?logo=go&logoColor=white">
  <img alt="Node.js 22.13+" src="https://img.shields.io/badge/Node.js-22.13%2B-339933?logo=nodedotjs&logoColor=white">
  <img alt="Windows / macOS / Linux" src="https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-555">
  <a href="https://github.com/jqxor/HydraRE/actions/workflows/local-web.yml"><img alt="CI" src="https://github.com/jqxor/HydraRE/actions/workflows/local-web.yml/badge.svg"></a>
  <a href="https://github.com/jqxor/HydraRE/releases"><img alt="Release" src="https://img.shields.io/github/v/release/jqxor/HydraRE?include_prereleases&sort=semver"></a>
</p>

<p align="center">
  <a href="#它是什么">简介</a> ·
  <a href="#平台与任务类型">平台</a> ·
  <a href="#ctf-板块">CTF</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#架构与目录">架构</a> ·
  <a href="#安全与数据">安全</a> ·
  <a href="README.en.md">English</a>
</p>

---

## 它是什么

HydraRe 是一个完全在本机运行的安全审查工作台。它把「选材料 → 选平台与方向 → Agent 规划执行 → 留存证据 → 交付报告」放在同一套任务模型里，并把 Android、Windows、Linux 与 CTF 四个场景分开处理。

核心组成：

- **Electron 桌面端 + Go sidecar**：桌面端只负责窗口与本地资源加载；Go 进程负责任务、Agent、设备、流量、数据库和报告。
- **React 工作台**：总览、任务、统一队列、样本库、流量、资产、情报、知识库、设备屏幕墙、设置和审计等页面。
- **Agent 运行时**：任务执行内核为 Oh My Pi（`omp`）RPC；HydraRe 负责任务队列、模型 Provider 注入、护栏审批、证据、子 Agent 事件与报告。支持 Skills/MCP 按需懒加载、自动注入的运行环境 Skill、上下文压缩与断点恢复。
- **Docker 工具容器**：jadx、radare2、Frida、nmap、nuclei、YARA、SQLMap、REA、局域网与 Web 工具，以及完整的 CTF 工具链。
- **证据链与报告**：任务证据不随模型结论消失；漏洞任务输出正式报告（Markdown + Word），CTF 任务输出专业 CTF Writeup（含题目元数据、TL;DR、关键解法、利用步骤、脚本索引、Flag 与验证、证据索引）。

---

## 平台与任务类型

创建任务时选择执行平台：

| 平台 | 执行环境 | 说明 |
| --- | --- | --- |
| **Android** | 绑定 ADB 真机 / 模拟器；静态分析在 Docker 工具容器 | 支持 APK 样本、服务端 / 客户端 / 双方向；可使用 Hook、HTTPS 采集、界面观察与设备屏幕墙 |
| **Windows** | Windows 宿主 PowerShell；静态分析在 Docker 工具容器 | 客户端分析面向本机 PE / 应用与本地信任边界；无需 Android 设备 |
| **Linux** | 优先 Docker 工具容器，否则 WSL；静态分析在 Docker 工具容器 | 客户端分析面向 ELF / 服务与本地信任边界；无需 Android 设备 |
| **CTF** | Docker 工具容器 | 与漏洞挖掘流程独立，多方向求解，目标是获取并验证 flag |

漏洞挖掘任务支持：

- **方向多选**：服务端、客户端或双方向。
- **样本库**：文件 / 文件夹 / 拖拽上传，不限制文件类型；Web 与部分场景可选择样本或不选。
- **统一队列**：任务整块拖拽排序、并行 / 顺序计划、暂停、恢复、取消；队列调度独立于 Agent 会话。
- **专属动态验证阶段**：主模块完成后自动追加验证阶段，逐项核对候选与证据。
- **目标编辑**：在创建时可填写「目的」与「共同验收」，运行时由宿主持续核对。
- **自动收尾**：任务完成后由报告 Agent 基于宿主事实生成报告；失败 / 阻塞 / 取消也会保留已完成结果。
- **自动重试与离线优先**：模型服务、上游接口或远端靶机暂时不可用时，任务保持排队并按指数退避自动重试，不自动暂停或置为 `blocked`；只有用户可暂停或取消。远端不可达时先完成可离线推进的逆向、静态分析和本地复现，本地做完仍缺靶机地址或账号登录时再向用户明确申请。

---

## CTF 板块

CTF 是独立平台与独立模块，不混入 Android / Windows / Linux 的漏洞挖掘验收逻辑，但同时也采用相同的agent编排架构。

### 创建 CTF 任务

- 选择平台 **CTF**。
- 多选方向：**Web / 逆向 / Pwn / Misc / Crypto**。
- 填写靶机地址（`host:port` 或 URL）、题目描述（支持粘贴题目、提示、flag 格式、附件说明）。
- 选择测试样本；可上传附件；离线题目可只选样本不填靶机。
- 自动使用默认目标：获取 flag 并提交可复现的解题过程与证据。

### 解题能力

- CTF 默认 Agents：主 Agent `ctf-lead`（Planner）与按方向派发的 Worker `ctf-web`、`ctf-reverse`、`ctf-pwn`、`ctf-misc`、`ctf-crypto`。
- CTF 默认 Skills：基于 OpenCode CTF 技能包的 `ctf-solver`（总流程）、`ctf-web` / `ctf-reverse` / `ctf-pwn` / `ctf-misc` / `ctf-crypto`（方向技能），以及 `ctf-anti-honeypot`（反蜜罐 / 假 flag 识别）；支持 Planner / Worker 并行、`agent_spawn_batch` / `agent_wait_any` 与独立输出目录。
- 工具箱内置 `ctf-mcp`（编解码 / 哈希 / flag 扫描 / HTTP 辅助）及 CTF 常用工具：
  `pwntools`、`pycryptodome`、`gmpy2`、`z3-solver`、`requests`、`unicorn`、`tshark`、`binwalk`、`foremost`、`steghide`、`exiftool`、`zbarimg`、`socat`、`netcat`、`radare2`、`gdb`、`qemu-user`、`sqlmap`、`nuclei`、`ffuf`、`nmap`。
- CTF 任务以实际响应、程序输出或解密结果中的 flag 为准。任何 flag 形态候选（无论真假）一经出现，宿主立即将其记录为任务产出并保存候选证据与 `handoff/ctf/flag.json`，前端同时弹出小提示；Agent 继续分析直到验证成功或用户暂停，但不会因反复验证同一候选而阻塞收尾。远程靶机不可达时先完成本地逆向、静态分析、payload/脚本构造与本地复现并按退避复测，本地完成后仍缺靶机或账号登录再向用户明确申请。
- 任务完成后生成 **CTF Writeup 报告**（Markdown + Word），写入任务的 `result/` 目录，采用专业 CTF 解题报告模板：题目元数据、TL;DR、题目材料与初步分析、关键解法、利用/求解步骤、脚本与命令索引、Flag 与验证、失败尝试 / 阻塞、证据索引；中途运行使用同结构的 CTF 进度报告，不再套用漏洞报告模板。若仅保留候选或未获取 flag，则如实记录验证状态与阻塞原因。

---

## 工作台能做什么

| 模块 | 能力 |
| --- | --- |
| **总览 / 成果** | 项目与任务概况、最近任务、成果总结与筛选；CTF 任务展示 flag 与求解结果 |
| **任务** | 创建、筛选、启动、暂停、恢复、取消、删除；查看执行路径、Capability 调用、证据、发现 / 线索、报告、Agent 对话 |
| **队列** | 运行 / 等待 / 可入队分组；整块拖拽排序与计划；取消排队不影响其他任务 |
| **样本库** | 任意文件上传、SHA-256、来源与版本信息；作为任务附件自动物化到工作区 |
| **流量与资产** | HTTP / HTTPS 明文采集、流量索引 / 详情 / PCAP、请求重放、端点资产目录 |
| **设备** | ADB 设备与模拟器注册、状态管理、设备屏幕墙、独立投屏窗口、界面观察与点击、环境与证书准备 |
| **情报 / 知识** | 任务与项目情报库、敏感材料加密保存、全局知识库；任务结束后由用户主动沉淀 |
| **设置** | Provider / 模型接入、Agent / Skill / MCP 管理、Docker 工具环境、工作目录与外观 |
| **审计 / 护栏** | 操作日志、护栏审批、命令 / HTTP 策略、审计导出与护栏复核 |

### Agent 编排

- 根 Agent 是 Planner，负责拆解、派发、整合与最终结论；子 Agent 是 Worker，执行单个 intent 并返回事实、证据与阻塞。
- 能力目录自动冻结到任务快照：主 Agent、子 Agent 均按需使用全部已启用的 Skills、MCP 与角色目录，不被旧角色白名单限制。
- 启动时自动加载 `运行环境` Skill，直接注入 OS、Shell 后端、工作区、临时目录与已探测工具版本/路径；版本探测结果在运行时内缓存 10 分钟，避免每个模块和每个任务重复执行环境探测命令。
- Skills 不随会话全量扫描：omp 以 `--no-skills` 启动，需要时通过 `hydrare_intel skill_load` 或读取 `.agents/skills/<id>/SKILL.md` 加载单个技能。
- 外部 MCP 懒加载：每个会话的 `.omp/mcp.json` 只直接启动内置 `hydrare_intel`，Docker / CTF / 安全工具等外部 MCP 经 `mcp_list` / `mcp_tools` / `mcp_call` 在首次使用时才启动并复用连接。
- 支持自动上下文压缩、检查点、断点续跑、子 Agent 中断保护、运行时/验收受阻自动退避重试与结果格式纠错；无人值守时不会自行暂停任务。
- 模型协议支持 OpenAI Responses、Chat Completions 与 Anthropic Messages；Provider 凭据加密保存。
- 支持导入 OpenDesign 本机运行时配置；也支持自定义 Provider / Agent / Skill / MCP。

---

## 快速开始

### 1. 使用 Electron 桌面端

任务执行依赖 Oh My Pi（`omp`）可执行文件。Windows 可执行 `irm https://omp.sh/install.ps1 | iex` 安装，或设置 `HYDRARE_OMP_BIN` 指向 `omp.exe`；HydraRe 也会自动查找 PATH 与 `%LOCALAPPDATA%\omp\omp.exe`。HydraRe 会为每个任务生成隔离的 omp 配置，将当前选择的 Provider、模型、MCP 与护栏扩展注入 omp RPC 会话。

Windows 构建产物在 `desktop/dist/`：

| 文件 | 用途 |
| --- | --- |
| `desktop/dist/win-unpacked/HydraRe.exe` | 免安装直接运行 |
| `desktop/dist/HydraRe-Setup-<version>.exe` | NSIS 安装包 |
| `desktop/dist/HydraRe-Portable-<version>.exe` | 便携版 |

Electron 启动时会：

- 自动选择空闲回环端口启动 Go sidecar；
- 注入随机 `X-HydraRe-Desktop-Token`，只允许 Electron 窗口访问 `/api`；
- 从资源目录加载 `web/dist` 与 Go sidecar；
- 默认数据目录：`%APPDATA%\HydraRe\data`（可用 `HYDRARE_DESKTOP_DATA_DIR` 覆盖）；
- 日志目录：`%APPDATA%\HydraRe\logs\sidecar.log`。

关闭窗口 / 退出应用时，sidecar 会随之停止。

### 2. 从源码构建 Electron 桌面端

需要 Go 1.25+、Node.js 22.13+、MinGW-w64 GCC（Windows）或 GCC / Clang（macOS / Linux）、Python 3。

```powershell
npm --prefix web ci
npm --prefix web run build

# 构建 Go sidecar（输出 bin\hydrare.exe）
go build -trimpath -o bin/hydrare.exe ./cmd/hydrare

# 安装桌面依赖并启动开发版 Electron
cd desktop
npm ci
npm start
```

打包 Electron：

```powershell
cd desktop
npm run pack    # 生成 dist\win-unpacked\HydraRe.exe
npm run dist    # 同时生成 NSIS 安装包和便携版
```

`npm run dist` 会自动先执行 sidecar 构建，再把 `bin/hydrare.exe`、`web/dist` 与 `docker/toolbox` 放入桌面端资源目录。

### 3. 本地开发 / 源码启动

```sh
# 安装并构建前端
npm --prefix web ci
npm --prefix web run build

# 构建并启动本地 Go 后端（默认 http://127.0.0.1:39190）
python3 scripts/build.py
./bin/hydrare
```

Windows PowerShell：

```powershell
npm --prefix web ci
python scripts/build.py
.\bin\hydrare.exe
```

也可以使用仓库脚本 `start.bat`（Windows）或 `start.command`（macOS / Linux）自动检查依赖、按需构建并启动本地 sidecar。源码启动的数据目录默认是仓库下的 `work/`。

开发调试命令：

```sh
make dev        # 启动 Go 服务
make web        # 启动 Vite 开发服务器
make test-go    # go test -race ./...
make test-web   # 前端测试 + 前端构建
make test       # Go 测试 + 前端测试 + 构建 + smoke
make package    # 生成当前系统发布包
```

### 4. 第一次配置

1. **创建项目**：填写项目名称和授权范围（URL / 域名 / IP 可留空；留空只表示不额外过滤，不代表可以测试范围外目标）。
2. **配置模型 Provider**：在设置页填写模型服务与密钥；任务执行需要模型，样本库、设备管理等可先独立使用。
3. **准备工具环境**：使用桌面端或 Docker 工具环境时，确保 Docker Desktop 已启动；首次可构建 `hydrare-toolbox:local` 镜像。
4. **选择平台并创建任务**：Android 绑定设备；Windows / Linux 选择方向和入口；CTF 选择方向并填写靶机 / 描述 / 附件。
5. **启动并跟踪**：从任务页或队列页启动；暂停 / 恢复 / 取消都会保留已有证据与工作目录。

---

## Docker 工具容器

仓库自带 `docker/toolbox/`，工具运行在只读根文件系统、`cap_drop: ALL`、`no-new-privileges` 的容器中，不写入宿主 PATH，默认不挂载 Docker socket。

构建与验证：

```powershell
docker compose -f docker/toolbox/compose.yml build
docker compose -f docker/toolbox/compose.yml run --rm toolbox "jadx --version"
```

国内网络可通过环境变量指定镜像源（详见 `docker/toolbox/README.md`）：

```powershell
$env:APT_MIRROR = 'mirrors.aliyun.com'
$env:GITHUB_MIRROR = 'https://ghfast.top/https://github.com'
$env:NODE_MIRROR = 'https://npmmirror.com/mirrors/node'
$env:PIP_INDEX_URL = 'https://mirrors.aliyun.com/pypi/simple'
docker compose -f docker/toolbox/compose.yml build
```

当前工具箱包含：

- 逆向 / 客户端：`jadx`、`apktool`、`radare2`、`binwalk`、`frida`、`REA`（含 `reverse-engineer-anything` skill）、`jadx-mcp`、`rea-mcp`；
- Web / 网络：`curl`、`wget`、`ffuf`、`nuclei`、`sqlmap`、`nmap`、`pentest-mcp`；
- 脚本 / 编译：`python3`、`node` 24、`gcc`、`clang`、`gdb`、`qemu-user`、`default-jdk-headless`；
- 文件 / 取证：`file`、`readelf`、`objdump`、`strings`、`YARA`、`LIEF`、`pefile`、`capstone`、`foremost`、`exiftool`、`steghide`、`zbarimg`、`tshark`；
- CTF：`pwntools`、`pycryptodome`、`gmpy2`、`z3-solver`、`requests`、`unicorn`、`socat`、`netcat`、`ctf-mcp`；
- 其他：`rust_ASC` MCP、Android platform-tools / build-tools（`adb`、`aapt`、`aapt2`、`apksigner`、`dexdump`、`apkanalyzer`）、`git`、`jq`、`ripgrep`。

桌面端会设置 `HYDRARE_DOCKER_TOOLBOX=1` 并自动注入工具箱 MCP；CTF 任务在镜像可用时也会自动获得工具箱 MCP。默认不向容器暴露 USB / ADB；需要容器访问 ADB 时按 `docker/toolbox/README.md` 显式配置 `ADB_SERVER_SOCKET`。

---

## 架构与目录

<p align="center">
  <img src="assets/architecture-flow.png" alt="HydraRe 架构流程图" width="100%">
</p>

<p align="center"><sub>流程图源文件：<a href="assets/architecture-flow.svg">assets/architecture-flow.svg</a></sub></p>

| 目录 | 职责 |
| --- | --- |
| `cmd/hydrare/` | Go sidecar 入口；支持 `report`、`import-legacy`、`mcp-intel`、`mcp-exec` 子命令 |
| `internal/ompagent/` | omp（Oh My Pi）RPC 执行内核适配：会话配置、事件/回调映射、护栏扩展与 MCP 注入 |
| `internal/agent/` | 旧版 Agent 契约、类型与历史会话兼容实现（生产任务默认由 omp 执行） |
| `internal/platform/` | 平台、任务、队列、证据、护栏、智能体目录、报告、设备、流量、情报、知识、CTF |
| `internal/modelapi/` | OpenAI Responses / Chat Completions / Anthropic Messages 适配 |
| `internal/guard/` | 命令与 HTTP 护栏、策略快照与审计 |
| `internal/traffic/` | 本地抓包代理：HTTP/1.1 明文、TLS、WebSocket 握手记录 |
| `internal/device/` | ADB、模拟器、VPN / CA、Frida、界面自动化 |
| `internal/reportdoc/` | Markdown / Word（DOCX）报告排版 |
| `internal/platform/defaults/` | 内置 Skills、Agents 与 manifest（当前 v40） |
| `docker/toolbox/` | 安全工具与 MCP 容器 |
| `assets/` | 架构流程图等文档资源 |
| `web/` | React + TypeScript 工作台 |
| `desktop/` | Electron 壳与打包配置（`main.js`、`preload.js`、`scripts/`、`assets/`） |
| `android-capture/` | Android 设备助手（Java，AGPL-3.0） |
| `scripts/` | 构建、启动、smoke 与辅助脚本 |

---

## 安全与数据

- **只监听本机**：sidecar 只绑定 `127.0.0.1` / `::1`，校验 `Host`、`Origin`、`Sec-Fetch-Site`；Electron 模式额外使用随机桌面 token 保护 `/api`。
- **凭证加密**：模型密钥、账号、Token 等使用 AES-GCM 加密保存，密钥是数据目录下的 `secret.key`。备份数据时请同时备份 `secret.key`，丢失后无法解密历史凭证。
- **工具隔离**：Docker toolbox 使用只读根文件系统、`cap_drop ALL`、`no-new-privileges`，默认不挂载 Docker socket。
- **操作审计**：API 操作、护栏判定、Agent 工具调用与模型使用情况均有记录。
- **默认不外发**：无遥测；只有你配置的模型服务、下载源、应用商店和测试目标会产生网络请求。使用外部模型时，任务上下文会发送到对应服务地址。
- **数据保留**：任务完成、失败或取消后平台不会自动删除任务目录；`work/` 与桌面数据目录可能包含 Cookie、Token、账号、flag、报告和业务数据，请限制访问并自行制定保留周期。
- **CTF 范围**：仅在题目授权范围内对靶机发送解题所需请求；不要攻击题目范围外目标、持久化破坏靶机或影响其他选手。

### 数据目录

桌面版默认：

```text
C:\Users\<用户名>\AppData\Roaming\HydraRe\data\
  hydrare.sqlite           主数据库
  agent.sqlite             Agent 数据库
  secret.key               凭证加密密钥
  workspaces\<项目>\<任务>\ 项目 / 任务工作区
  samples\<样本ID>.blob     全局样本
  resources\               设备资源采集
  appstore-downloads\      应用商店下载
```

源码 / 本地 Web 默认在仓库下 `work/`，布局相同。工作目录可以在设置中修改；已有项目与样本保留原路径，不会自动搬移。

---

## 合规使用

HydraRe 仅用于**自有系统内部审查、明确授权的委托测试、CTF 题目求解和合法教学演示**。使用者应在测试前取得授权，并对测试范围、数据处理、flag 提交和报告披露负责；不要用于未授权攻击、侵犯隐私或破坏系统。以下为合规提示，不构成法律意见：

- **测试授权**：在项目 / 工单中明确目标、账号、允许操作和时段；第三方接口与外部模型需单独确认授权与数据处理边界。
- **证据留存**：优先使用测试账号、合成数据与最小必要的非敏感证据；敏感材料限制查阅、导出和保留周期。
- **外部模型**：发送任务上下文前确认接收方、处理地点与必要字段；涉及个人信息时遵守适用的出境与委托处理要求。
- **漏洞披露**：发现漏洞后优先通过产品方安全渠道提交影响版本、证据和修复建议，遵守漏洞披露相关规定。

本项目按现状提供，不附带任何明示或暗示担保；作者不对使用者未经授权或超出范围的行为承担责任。

---

## 开发与测试

```sh
gofmt -w cmd internal
go vet ./...
go test ./internal/platform
npm --prefix web test
npm --prefix web run build
```

- 后端重点测试覆盖平台约束、CTF 任务创建 / 结果 / 报告、队列调度、默认资源、运行时、报告生成等。
- 前端测试覆盖任务创建（含 CTF 方向、题目描述、样本可选）、任务详情、报告、成果页、队列与设置等。
- 提交前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)；安全问题请按 [SECURITY.md](SECURITY.md) 私密报告，不要开公开 Issue。

---

## 许可证与致谢

本项目以 **GNU Affero General Public License v3.0（AGPL-3.0-only）** 发布，见 [LICENSE](LICENSE)。

HydraRe 是基于 [Baiz](https://github.com/Seren0721/Biaz)（Copyright (C) 2026 Baiz contributors）修改的衍生版本；原项目版权与许可证声明按 AGPL-3.0 保留，详见 [NOTICE](NOTICE)。

`android-capture/` 派生自 [HTTP Toolkit for Android](https://github.com/httptoolkit/httptoolkit-android)，同样以 AGPL-3.0 发布；来源、修改与第三方声明见 [android-capture/THIRD_PARTY.md](android-capture/THIRD_PARTY.md) 与 [android-capture/LICENSE](android-capture/LICENSE)。

界面字体 IBM Plex Sans / IBM Plex Mono 使用 SIL Open Font License 1.1；内置 CTF Skills 保留其 OpenCode / ClawHub 上游 MIT / MIT-0 许可（`ctf-anti-honeypot` 为本项目原创，MIT）；其余依赖许可证随各自模块保留。完整说明见 [NOTICE](NOTICE)。

---

HydraRe 用于**授权范围内**的安全审查与 CTF 解题。请先取得授权，再开始测试。
