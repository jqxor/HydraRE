# HydraRe 工具容器

工具只安装在容器里，宿主机不落工具依赖，下载缓存也保存在 Docker volume。镜像从 `debian:bookworm-slim` 构建，公开工具按固定版本下载，r2 deb 和内置 MCP 服务直接来自仓库的 `vendor/`、`mcp/`，不依赖 rekiller 镜像或本机工具目录。REA（`rea-agents@7.2.0`，来自 https://github.com/morluto/rea ）随镜像安装，并附带对应样本的逆向 skills。

## 包含的工具

镜像包含：

- `jadx`、`binwalk`
- `radare2` 6.2.6（`r2`）
- 内置 MCP：`pentest-mcp`、`rust_ASC`、`jadx-mcp`、`rea mcp`、`ctf-mcp`（CTF 编解码/哈希/flag 扫描/HTTP 辅助）
- `rea` / `rea-agents` 7.2.0（CLI + MCP，https://github.com/morluto/rea ），逆向 skills 同步在 `/opt/hydrare-skills/reverse-engineer-anything/`（含 `references/` 下的 Android、native/artifacts、JavaScript、runtime 等指南；HydraRe 默认技能库也同步了同一份）
- `frida` / `frida-tools`
- `nmap`、`nuclei`、`ffuf`
- `sqlmap`、`apktool`、Android platform-tools 与 build-tools（`aapt`、`aapt2`、`apksigner`、`dexdump`、`apkanalyzer`）
- `default-jdk-headless`（完整 JDK，供 REA 的 JADX 静态分析使用；`REA_JADX_MCP_JAR` 指向镜像内 `jadx-headless-mcp.jar`）
- `file`、`readelf`、`objdump`、YARA、LIEF、pefile、capstone
- CTF 工具：`pwntools`、`pycryptodome`、`gmpy2`、`z3-solver`、`requests`、`unicorn`、`tshark`、`binwalk`、`foremost`、`steghide`、`exiftool`、`zbarimg`、`socat`、`netcat`
- `python`、`node` 24、`gcc`、`clang`、`gdb`、`qemu`
- `apktool`、`unzip`、`jq`、`ripgrep` 等常用工具

具体以镜像内 `which` 为准：

```powershell
.\docker\toolbox\run.ps1 "which jadx frida nmap nuclei ffuf; jadx --version"
```

## 使用

Windows：

```powershell
.\docker\toolbox\run.ps1 "jadx --version"
.\docker\toolbox\run.ps1 "r2 -A -q -c 'aaa; afl' /work/samples/target"
.\docker\toolbox\run.ps1 "rea --version"
.\docker\toolbox\run.ps1 "rea doctor --json"
.\docker\toolbox\run.ps1 "frida-ps -U"
.\docker\toolbox\run.ps1 "nmap -sT -p 443 example.com"
```

MCP 服务也随镜像提供，默认走 stdio：

```text
pentest-mcp
rust_ASC mcp
jadx-mcp
rea mcp
ctf-mcp
```

在 HydraRe 的 MCP 配置里把可执行程序填为对应命令即可；`jadx-mcp` 需要的 `jadx-headless-mcp.jar` 已包含在镜像中。HydraRe 桌面模式下会把 `rea-mcp` 作为内置工具箱 MCP 注入任务；REA 在容器内看到的 `/work` 对应当前任务工作区。

REA 的 `reverse-engineer-anything` skill（含 `references/`）同时放在镜像 `/opt/hydrare-skills/` 和 HydraRe 默认 skill 库；任务工作区会自动物化到 `.agents/skills/reverse-engineer-anything/`。镜像不含 Hopper / Ghidra / IDA 桌面引擎，也不包含 sigrok-cli 等可选外设依赖；TShark、pwntools、pycryptodome、gmpy2、z3-solver 等 CTF 常用工具已随「CTF 工具环境」安装。REA 依赖缺失可选 provider 的路径会报告不可用，其余内置静态路径（Android APK（JADX + 完整 JDK）、JavaScript/Electron、.NET、Go、EFI/固件（binwalk）等）可在容器内使用。

国内网络构建时可指定 Debian 镜像源与 GitHub 下载镜像，例如：

```powershell
$env:APT_MIRROR = 'mirrors.aliyun.com'
$env:GITHUB_MIRROR = 'https://gh-proxy.com/https://github.com'
$env:NODE_MIRROR = 'https://npmmirror.com/mirrors/node'
$env:PIP_INDEX_URL = 'https://mirrors.aliyun.com/pypi/simple'
docker compose -f docker/toolbox/compose.yml build
```

macOS / Linux：

```sh
./docker/toolbox/run.sh "jadx --version"
./docker/toolbox/run.sh "nmap -sT -p 443 example.com"
```

`run.ps1` / `run.sh` 会把当前仓库挂载为 `/work`，容器内下载到 `/tool-cache`，不会写宿主机的 Python/npm/工具目录。

## 隔离

`compose.yml` 默认：

```text
read_only: true
cap_drop: ALL
no-new-privileges
pids_limit: 512
mem_limit: 8g
tmpfs /tmp
```

工作区挂载：

```text
${HYDRARE_WORKSPACE:-仓库根目录} → /work
hydrare-tool-cache volume → /tool-cache
```

工具缓存、pip/npm/cargo 下载都在 `/tool-cache` volume 中；删除容器不会删缓存，删除 volume 才会。

## 设备与 ADB

容器内的 ADB/Frida 不自动拥有宿主 USB。两种方式：

1. **设备命令留在宿主执行**，只把分析工具（jadx/frida 脚本/nmap/ffuf 等）放进容器
2. 通过宿主 ADB server 暴露给容器：

```powershell
adb -a nodaemon server
$env:ADB_SERVER_SOCKET = 'tcp:host.docker.internal:5037'
.\docker\toolbox\run.ps1 "adb devices"
```

Frida 同理，建议在宿主启动 `frida-server`，容器使用 `-H host.docker.internal:27042`，不要给容器 USB 权限。

## 强制约定

- 不在宿主机执行 `pip install` / `npm install` 安装安全工具
- 不在宿主机运行扫描器、反编译器和 Frida 客户端
- 所有工具输出写到 `/work` 或 `/tool-cache`
- 需要新工具时，修改 `Dockerfile` 或在容器内安装到 `/tool-cache`，不装宿主机

## 重建

```powershell
docker compose -f docker/toolbox/compose.yml build
```

构建上下文会读取仓库内的 `docker/toolbox/vendor/radare2_6.2.6_amd64.deb`、`docker/toolbox/mcp/`。换机器时不需要预先导入旧的 rekiller 镜像。
