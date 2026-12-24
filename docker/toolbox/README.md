# HydraRe 工具容器

工具只安装在容器里，宿主机不落工具依赖，下载缓存也保存在 Docker volume。镜像从 `debian:bookworm-slim` 构建，公开工具按固定版本下载，r2 deb 和三个 MCP 服务直接来自仓库的 `vendor/`、`mcp/`，不依赖 rekiller 镜像或本机工具目录。

## 包含的工具

镜像包含：

- `jadx`、`binwalk`
- `radare2` 6.2.6（`r2`，替代 IDA）
- 仓库内 MCP：`pentest-mcp`、`rust_ASC`、`jadx-mcp`
- `frida` / `frida-tools`
- `nmap`、`nuclei`、`ffuf`
- `sqlmap`、`apktool`、Android platform-tools 与 build-tools（`aapt`、`aapt2`、`apksigner`、`dexdump`、`apkanalyzer`）
- `file`、`readelf`、`objdump`、YARA、LIEF、pefile、capstone
- `python`、`node`、`gcc`、`clang`、`gdb`、`qemu`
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
.\docker\toolbox\run.ps1 "frida-ps -U"
.\docker\toolbox\run.ps1 "nmap -sT -p 443 example.com"
```

MCP 服务也随镜像提供，默认走 stdio：

```text
pentest-mcp
rust_ASC mcp
jadx-mcp
```

在 HydraRe 的 MCP 配置里把可执行程序填为对应命令即可；`jadx-mcp` 需要的 `jadx-headless-mcp.jar` 已包含在镜像中。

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
