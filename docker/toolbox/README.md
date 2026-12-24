# HydraRe 工具容器

把 rekiller 运行时镜像里的安全工具复用到 HydraRe，工具只安装在容器里，宿主机不落工具依赖，下载缓存也保存在 Docker volume。

## 包含的工具

镜像基于 `mianhuatang11/rekiller:latest`，已包含：

- `jadx`、`binwalk`
- IDA Pro 9.4、`idat`、`idalib`（来自 rekiller 基底镜像；使用前确认 Hex-Rays 许可）
- `frida` / `frida-tools`
- `nmap`、`nuclei`、`ffuf`、`interactsh-client`
- `sqlmap`、`apktool`、Android platform-tools 与 build-tools（`aapt`、`aapt2`、`apksigner`、`dexdump`、`apkanalyzer`）
- `file`、`readelf`、`objdump`、YARA、LIEF、pefile、capstone
- `python`、`node`、`gcc`、`clang`、`gdb`、`qemu`
- `apktool`、`unzip`、`jq`、`ripgrep` 等常用工具
- `pentest-mcp`、`rust_ASC`

具体以镜像内 `which` 为准：

```powershell
.\docker\toolbox\run.ps1 "which jadx frida nmap nuclei ffuf; jadx --version"
```

## 使用

Windows：

```powershell
.\docker\toolbox\run.ps1 "jadx --version"
.\docker\toolbox\run.ps1 "idat -A /work/samples/target.i64"
.\docker\toolbox\run.ps1 "frida-ps -U"
.\docker\toolbox\run.ps1 "nmap -sT -p 443 example.com"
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

基底镜像可替换：

```powershell
$env:REKILLER_IMAGE = 'mianhuatang11/rekiller:latest'
docker compose -f docker/toolbox/compose.yml build
```
